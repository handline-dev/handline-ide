package nodes

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/hold"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepool"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

// Disk is the runner's machine as the worktree pool works a project there (runner.git, runner.path, runner.mkdir, runner.running,
// runner.setup), and its files as fileon reaches them (runner.file). A call the link does not carry reads as git failing, Path's
// error, a process still running.
// Two Disks of one machine are equal.
func (r *Runner) Disk() worktreepool.Disk { return disk{r.reg, r.node} }

type disk struct {
	reg  *Registry
	node string
}

func (d disk) call(method string, p map[string]any, wait time.Duration) (map[string]any, error) {
	return d.reg.callWithin(d.node, method, p, wait)
}

func seconds(limit time.Duration) int64 { return max(int64(limit/time.Second), 1) }

func (d disk) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	got, err := d.call("runner.git", map[string]any{"dir": dir, "args": args, "limit_s": seconds(limit)}, limit+CallWait)
	if err != nil {
		return gitrun.Result{RC: -1, Stderr: err.Error()}
	}
	rc, _ := rpc.AsInt(got["rc"])
	out, _ := got["stdout"].(string)
	errs, _ := got["stderr"].(string)
	return gitrun.Result{RC: int(rc), Stdout: out, Stderr: errs}
}

// Lines is one page of a committed file read on the runner (runner.git.lines): only the page crosses the link.
func (d disk) Lines(dir, commit, path string, from, to int, limit time.Duration) (gitrun.LinesResult, error) {
	got, err := d.call("runner.git.lines", map[string]any{"dir": dir, "commit": commit, "path": path, "from": from, "to": to,
		"limit_s": seconds(limit)}, limit+CallWait)
	if err != nil {
		return gitrun.LinesResult{}, linesError(d.reg.nodeName(d.node), err)
	}
	total, _ := rpc.AsInt(got["total"])
	first, _ := rpc.AsInt(got["from"])
	last, _ := rpc.AsInt(got["to"])
	res := gitrun.LinesResult{Lines: []string{}, Total: int(total), From: int(first), To: int(last)}
	list, _ := got["lines"].([]any)
	for _, v := range list {
		s, _ := v.(string)
		res.Lines = append(res.Lines, s)
	}
	return res, nil
}

// linesError is how a failed runner.git.lines reads: a runner from before it is told to update, a refusal says its reason.
func linesError(machine string, err error) error {
	var re *rpc.Error
	switch {
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod:
		return errors.New(machine + " runs an older Handline; update it to see these lines")
	case errors.As(err, &re) && re.Code == "refused":
		return errors.New(re.Message)
	}
	return err
}

func (d disk) Path(p string) (worktreepool.PathInfo, error) {
	got, err := d.call("runner.path", map[string]any{"path": p}, CallWait)
	if err != nil {
		return worktreepool.PathInfo{}, err
	}
	info := worktreepool.PathInfo{Real: p}
	info.Exists, _ = got["exists"].(bool)
	info.Dir, _ = got["dir"].(bool)
	if real, _ := got["real"].(string); real != "" {
		info.Real = real
	}
	return info, nil
}

func (d disk) IsDir(p string) (bool, error) {
	info, err := d.Path(p)
	return info.Dir, err
}

// Real is p resolved there; p as it is when the machine did not answer.
func (d disk) Real(p string) string {
	info, err := d.Path(p)
	if err != nil {
		return p
	}
	return info.Real
}

// fileWait bounds a runner.file call: each carries at most a piece of a file, and a shared doc waits on it.
const fileWait = 15 * time.Second

// File is one runner.file call there (fileon.Machine).
func (d disk) File(p map[string]any) (map[string]any, error) {
	return d.call("runner.file", p, fileWait)
}

func (d disk) MkdirAll(dir string) error {
	_, err := d.call("runner.mkdir", map[string]any{"path": dir}, CallWait)
	return err
}

func (d disk) Node() string { return d.node }

func (d disk) Running(pid int, started int64) bool {
	got, err := d.call("runner.running", map[string]any{"pid": pid, "started": started}, CallWait)
	if err != nil {
		return true
	}
	running, _ := got["running"].(bool)
	return running
}

func (d disk) Setup(repo, wt string, s worktreesetup.Setup, now time.Time, limit time.Duration) worktreesetup.Result {
	failed := worktreesetup.Result{At: now.UTC().Format(time.RFC3339), Worktree: wt, Copied: []string{}, Missing: []string{}}
	got, err := d.call("runner.setup", map[string]any{"repo": repo, "worktree": wt, "script": s.Script, "copy": s.Copy,
		"limit_s": seconds(limit)}, limit+CallWait)
	if err != nil {
		failed.Error = err.Error()
		return failed
	}
	b, err := json.Marshal(got)
	var res worktreesetup.Result
	if err == nil {
		err = json.Unmarshal(b, &res)
	}
	if err != nil {
		failed.Error = err.Error()
		return failed
	}
	return res
}

// DiskOf is the machine agent's project is on (its open task's machine, else its workspace's), as the worktree pool works it: nil for the master's own and for
// an agent on no workspace, the runner's Disk for another, or why that machine cannot be reached now, a wait (hold.DeviceOffline).
func (r *Registry) DiskOf(agent string) (worktreepool.Disk, string) {
	node, err := r.deskMachine(agent)
	if err != nil {
		return nil, "its project's machine could not be read: " + err.Error()
	}
	if node == "" || node == r.Self {
		return nil, ""
	}
	run, err := r.Runner(node)
	if err != nil {
		return nil, hold.Reason{Kind: hold.DeviceOffline, Device: node, Name: r.nodeName(node), Cause: r.unreachable(node)}.Text()
	}
	return run.Disk(), ""
}

// deskMachine is the machine agent's folder is on: the one its session runs or next starts on (placement.Placer.Machine).
func (r *Registry) deskMachine(agent string) (string, error) {
	if placer, ok := r.Placer.(interface{ Machine(string) string }); ok {
		return placer.Machine(agent), nil
	}
	return r.machineOf(agent)
}

// machineOf is the machine agent's project is on: the one its open task is placed on (a copy of its workspace is there), else the one a
// person picked for it, else its workspace's, "" for none.
func (r *Registry) machineOf(agent string) (string, error) {
	key, err := paths.AgentKeyIn(r.DB, agent)
	if err != nil || key == "" {
		return "", err
	}
	if t, err := team.TaskPlaceOf(r.DB, key); err != nil || t.Device != "" {
		return t.Device, err
	}
	if pick, err := team.AgentDevicePick(r.DB, key); err != nil || pick != "" {
		return pick, err
	}
	_, id, ok := actor.Parse(key)
	if !ok {
		return "", nil
	}
	var machine sql.NullString
	err = r.DB.QueryRowContext(context.Background(),
		"SELECT w.machine FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE a.id = ?", id).Scan(&machine)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return machine.String, err
}

// Project is node as projects are made there (runner.project), or why it cannot be reached now.
func (r *Registry) Project(node string) (projectdir.Remote, error) {
	if _, err := r.Runner(node); err != nil {
		return nil, rpc.Refused(r.nodeName(node)+" is offline", "state", "")
	}
	return project{disk{r, node}, r.nodeName(node)}, nil
}

type project struct {
	d    disk
	name string
}

func (p project) Project(op string, params map[string]any, wait time.Duration) (map[string]any, error) {
	q := map[string]any{"op": op}
	for k, v := range params {
		q[k] = v
	}
	q["machine"] = p.name // the runner's refusals name it as people know it
	return p.d.call("runner.project", q, wait)
}

func (p project) Name() string { return p.name }
