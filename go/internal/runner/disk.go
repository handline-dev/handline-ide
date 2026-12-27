package runner

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

// The master works a project on this machine through these (worktreepool.Disk over the link): git in its folders, a path's facts, a
// folder made, a process asked after, the project's setup in a new worktree.

// diskLimit bounds a git call or a setup the master asks for.
const diskLimit = 10 * time.Minute

func absPath(p map[string]any, key string) (string, error) {
	s, _ := p[key].(string)
	if !filepath.IsAbs(s) {
		return "", rpc.BadRequestError(key+" is an absolute path", key, rpc.InvalidParams)
	}
	return s, nil
}

func stringList(p map[string]any, key string) ([]string, error) {
	list, ok := p[key].([]any)
	if p[key] != nil && !ok {
		return nil, rpc.BadRequestError(key+" is a list of strings", key, rpc.InvalidParams)
	}
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, ok := v.(string)
		if !ok {
			return nil, rpc.BadRequestError(key+" is a list of strings", key, rpc.InvalidParams)
		}
		out = append(out, s)
	}
	return out, nil
}

func limitOf(p map[string]any) time.Duration {
	if s, ok := rpc.AsInt(p["limit_s"]); ok && s > 0 {
		return min(time.Duration(s)*time.Second, diskLimit)
	}
	return diskLimit
}

// diskGit runs git as the runner runs its own: no one at it (no prompt, no ext:: remote), stopped with the runner.
func (r *Runner) diskGit(p map[string]any) (any, error) {
	dir, err := absPath(p, "dir")
	if err != nil {
		return nil, err
	}
	args, err := stringList(p, "args")
	if err != nil || len(args) == 0 {
		return nil, rpc.BadRequestError("args is a list of strings", "args", rpc.InvalidParams)
	}
	ctx, cancel := context.WithTimeout(context.Background(), limitOf(p))
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	cmd := gitrun.Command(ctx, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append(gitrun.NoPrompts(protocols), "LC_ALL=C")...)
	// the whole group goes at the limit: a helper git starts (ssh) would hold its output open past a kill of git alone
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, diskGitCancelSignal(args)) }
	cmd.WaitDelay = time.Second
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	rc := 0
	var exit *exec.ExitError
	switch err := cmd.Run(); {
	case err == nil:
	case errors.As(err, &exit) && ctx.Err() == nil:
		rc = exit.ExitCode()
	case ctx.Err() != nil:
		return map[string]any{"rc": -1, "stdout": "", "stderr": "git timed out"}, nil
	default:
		return map[string]any{"rc": -1, "stdout": "", "stderr": err.Error()}, nil
	}
	res := map[string]any{"rc": rc, "stdout": out.String(), "stderr": errb.String()}
	if b, err := json.Marshal(res); err != nil || len(b) > gitReplyMax {
		return map[string]any{"rc": -1, "stdout": "", "stderr": fmt.Sprintf("git's output is too large to send (%d bytes)", out.Len())}, nil
	}
	return res, nil
}

func diskGitCancelSignal(args []string) syscall.Signal {
	for len(args) >= 2 && args[0] == "-c" {
		args = args[2:]
	}
	if len(args) >= 2 && args[0] == "maintenance" && args[1] == "run" {
		return syscall.SIGTERM // Git removes its maintenance lock when it handles SIGTERM.
	}
	return syscall.SIGKILL
}

// gitReplyMax is the largest runner.git answer: past the link's message limit the link itself would close.
const gitReplyMax = rpc.MaxLineBytes - 64<<10

func diskPath(p map[string]any) (any, error) {
	path, err := absPath(p, "path")
	if err != nil {
		return nil, err
	}
	fi, serr := os.Stat(path)
	return map[string]any{"exists": serr == nil, "dir": serr == nil && fi.IsDir(), "real": worktreelock.Real(path)}, nil
}

func diskMkdir(p map[string]any) (any, error) {
	path, err := absPath(p, "path")
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(path, 0o755); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}

func diskRunning(p map[string]any) (any, error) {
	pid, ok1 := rpc.AsInt(p["pid"])
	started, ok2 := rpc.AsInt(p["started"])
	if !ok1 || !ok2 {
		return nil, rpc.BadRequestError("pid and started are integers", "pid", rpc.InvalidParams)
	}
	return map[string]any{"running": worktreelock.Running(int(pid), started)}, nil
}

func diskSetup(p map[string]any) (any, error) {
	repo, err := absPath(p, "repo")
	if err != nil {
		return nil, err
	}
	wt, err := absPath(p, "worktree")
	if err != nil {
		return nil, err
	}
	cp, err := stringList(p, "copy")
	if err != nil {
		return nil, err
	}
	script, _ := p["script"].(string)
	s := worktreesetup.Setup{Script: script, Copy: cp}
	if err := worktreesetup.Check(s); err != nil {
		return nil, rpc.BadRequestError(err.Error(), "script", rpc.InvalidParams)
	}
	return worktreesetup.Run(repo, wt, s, time.Now(), limitOf(p)), nil
}

// diskGitLines is one page of a committed file, read here so only the page crosses the link.
func (r *Runner) diskGitLines(p map[string]any) (any, error) {
	dir, err := absPath(p, "dir")
	if err != nil {
		return nil, err
	}
	commit, _ := p["commit"].(string)
	path, _ := p["path"].(string)
	from, _ := rpc.AsInt(p["from"])
	to, _ := rpc.AsInt(p["to"])
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-r.stop:
			cancel()
		case <-ctx.Done():
		}
	}()
	res, err := gitrun.LinesHere(ctx, dir, commit, path, int(from), int(to), limitOf(p))
	if err != nil {
		return nil, rpc.Refused(err.Error(), "git", "")
	}
	reply := map[string]any{"lines": res.Lines, "total": res.Total, "from": res.From, "to": res.To}
	if b, err := json.Marshal(reply); err != nil || len(b) > gitReplyMax {
		return nil, rpc.Refused(fmt.Sprintf("these lines are too large to send (%d bytes)", len(b)), "git", "")
	}
	return reply, nil
}
