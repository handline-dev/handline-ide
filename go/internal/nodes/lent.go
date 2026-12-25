package nodes

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/lentrun"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// leaseRun is lease.run: a command of a session here, run on another machine of the cluster at the session's worktree as it is now.
// Its output reaches the caller as lease.run.output notices while it runs, and what it changed in files git does not ignore comes back
// into the worktree. With no machine named, the sharing policy places it (placeHeavy), and the answer is here when it stays here.
// When it cannot run there (the machine is offline or goes away, or lacks the command's tool) the answer is home,
// one line saying why, and the caller runs it here. Each run is kept as a lent_run event: the machine, its minutes and its exit.
func (r *Registry) leaseRun(c *rpc.Conn, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	on, _ := p["on"].(string)
	dir, _ := p["dir"].(string)
	var argv []string
	list, _ := p["argv"].([]any)
	for _, a := range list {
		if s, ok := a.(string); ok {
			argv = append(argv, s)
		}
	}
	if agent == "" || !filepath.IsAbs(dir) || len(argv) == 0 || len(argv) != len(list) {
		return nil, rpc.BadRequestError("lease.run takes an agent, an absolute dir and an argv", "argv", rpc.InvalidParams)
	}
	if err := c.RequireSelf(agent); err != nil {
		return nil, err
	}
	use := r.callServed(agent, argv)
	var node, name string
	var end func()
	if on == "" {
		elsewhere, err := r.Elsewhere(c.Caller.Key)
		if err != nil {
			return nil, err
		}
		if elsewhere {
			return map[string]any{"machine": r.NodeName(r.Self), "minutes": 0, "here": true}, nil
		}
		if node, end = r.placeHeavy(); node == "" {
			return map[string]any{"machine": r.NodeName(r.Self), "minutes": 0, "here": true}, nil
		}
		name = r.NodeName(node)
	} else if node, name = r.lentNode(on); node == "" {
		return r.notLinked(on)
	} else {
		end = r.running(node)
	}
	began := time.Now()
	out := r.runOn(c, agent, node, name, dir, argv)
	end()
	minutes := math.Round(time.Since(began).Minutes()*10) / 10
	home, _ := out["home"].(string)
	exit, _ := out["exit"].(int)
	if _, err := db.AddEvent(r.DB, agent, "lent_run", db.KV{K: "node", V: node}, db.KV{K: "machine", V: name},
		db.KV{K: "minutes", V: minutes}, db.KV{K: "exit", V: exit}, db.KV{K: "home", V: home},
		db.KV{K: "use", V: use}); err != nil && r.Log != nil {
		r.Log("lease.run: the run of %s on %s could not be kept: %v", agent, name, err)
	}
	select {
	case <-c.Done():
		return nil, errors.New("the caller hung up")
	default:
	}
	out["machine"], out["minutes"] = name, minutes
	return out, nil
}

// lentNode is the linked machine on names (its id or the name a person gave it, sameName) and its name; "" when none is.
func (r *Registry) lentNode(on string) (node, name string) {
	for _, n := range r.Linked() {
		if name := r.NodeName(n); n == on || sameName(name, on) {
			return n, name
		}
	}
	return "", ""
}

// notLinked answers a run on a machine no link is to now: home when the cluster has a machine of that name (it sleeps or reconnects), so
// the caller runs it here after one line; not_found, naming the cluster's machines, when none has the name, so nothing runs.
func (r *Registry) notLinked(on string) (any, error) {
	ids, err := db.NodeIDs(r.DB)
	if err != nil {
		return nil, err
	}
	var names []string
	for _, id := range ids {
		name := r.NodeName(id)
		if id == on || sameName(name, on) {
			return map[string]any{"machine": name, "minutes": 0, "home": "on " + name + ", it is not linked now"}, nil
		}
		names = append(names, strconv.Quote(name))
	}
	return nil, rpc.NotFoundError("no machine of the cluster is named " + strconv.Quote(on) + "; it has " + strings.Join(names, ", "))
}

// sameName is whether two machine names are one: every Unicode space as one ASCII space, case ignored. macOS writes a no-break space in
// a name such as MacBook Air, which a person types as a plain one.
func sameName(a, b string) bool {
	return strings.EqualFold(strings.Join(strings.Fields(a), " "), strings.Join(strings.Fields(b), " "))
}

// runOn runs argv on node at dir's worktree as it is now, which is agent's own: the answer's exit, files and changes, or its home.
func (r *Registry) runOn(c *rpc.Conn, agent, node, name, dir string, argv []string) map[string]any {
	homeAs := func(format string, a ...any) map[string]any {
		return map[string]any{"home": "on " + name + ", " + fmt.Sprintf(format, a...)}
	}
	elsewhere, err := r.Elsewhere(c.Caller.Key)
	if err != nil {
		return homeAs("the session's place is not known: %v", err)
	}
	if node == r.Self || elsewhere {
		return homeAs("nothing runs for a session that is not on the main computer")
	}
	own, err := r.ownWorktree(agent, dir)
	if err != nil {
		return homeAs("nothing runs outside the session's own worktree: %v", err)
	}
	top, rel, err := lentrun.Top(dir)
	if err != nil {
		return homeAs("nothing runs outside a git worktree: %v", err)
	}
	if !under(top, own) { // a plain folder inside another checkout: that checkout is not the session's
		return homeAs("nothing runs outside the session's own worktree: %s is in the checkout %s", dir, top)
	}
	project, err := lentrun.Project(top)
	if err != nil {
		return homeAs("%v", err)
	}
	commit, omitted, err := lentrun.Snapshot(top)
	if err != nil {
		return homeAs("the worktree could not be taken as a commit: %v", err)
	}
	tmp, err := os.MkdirTemp("", "hlrun")
	if err != nil {
		return homeAs("%v", err)
	}
	defer os.RemoveAll(tmp)
	base := lentrun.BaseOf(top)
	tips := append([]string{commit}, base.Commits()...)
	if err := r.sendCommit(node, project, top, tips, filepath.Join(tmp, "run.bundle"), filepath.Base(tmp)); err != nil {
		return homeAs("its clone could not take the worktree: %v", err)
	}
	if len(omitted) > 0 {
		for index, name := range omitted {
			omitted[index] = strconv.Quote(name)
		}
		line := "hl use: left out private untracked files: " + strings.Join(omitted, ", ") + "\n"
		for start := 0; start < len(line); start += CopyChunk {
			if !sendRunOutput(c, 2, []byte(line[start:min(start+CopyChunk, len(line))])) {
				return map[string]any{"home": "the caller hung up"}
			}
		}
	}
	end := r.streamRun(c, node, name, map[string]any{"project": project, "commit": commit, "dir": rel, "argv": argv,
		"base": map[string]any{"refs": base.Refs, "origin_head": base.OriginHead}, "identity": lentrun.Identity(top)})
	if end == nil {
		return map[string]any{"home": "the caller hung up"}
	}
	if home, _ := end["home"].(string); home != "" {
		if _, gone := end["gone"]; gone {
			return map[string]any{"home": home}
		}
		return homeAs("%s", home)
	}
	exit, _ := rpc.AsInt(end["exit"])
	files, _ := rpc.AsInt(end["files"])
	out := map[string]any{"exit": int(exit), "files": int(files)}
	if why, _ := end["changes"].(string); why != "" {
		out["changes"] = why
	} else if files > 0 {
		if why := r.bringBack(node, project, fmt.Sprint(end["stream"]), top, filepath.Join(tmp, "run.patch")); why != "" {
			out["changes"] = why
		}
	}
	return out
}

// ownWorktree is the worktree of agent's that dir is in, links resolved: the one its row records or a desk it holds beside it. The run
// reads that folder and writes into it, so a folder that is not the session's own is refused, by its real place.
func (r *Registry) ownWorktree(agent, dir string) (string, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", err
	}
	var own []string
	row, err := db.GetAgentState(r.DB, agent)
	if err != nil {
		return "", err
	}
	if row != nil {
		own = append(own, worktreepaths.RecordedPath(row.Worktree.String))
	}
	desks, err := worktreepool.List(r.DB, "")
	if err != nil {
		return "", err
	}
	for _, d := range desks {
		if d.Holder == agent {
			own = append(own, d.Path)
		}
	}
	for _, path := range own {
		if path == "" {
			continue
		}
		if at, err := filepath.EvalSymlinks(path); err == nil && under(real, at) {
			return at, nil
		}
	}
	return "", fmt.Errorf("%s is not in it", dir)
}

// under is whether path is dir or inside it; both are real paths.
func under(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// bringBack applies what node's run stream changed to the worktree at top: "" once done, else why not, naming where the patch is kept
// when it was read but did not apply.
func (r *Registry) bringBack(node, project, stream, top, patch string) string {
	if err := r.takePatch(node, project, stream, patch); err != nil {
		return err.Error()
	}
	err := lentrun.Apply(top, patch)
	if err == nil {
		return ""
	}
	if kept, kerr := lentrun.Keep(top, patch); kerr == nil {
		return fmt.Sprintf("%v; the patch is kept at %s for git apply", err, kept)
	}
	return err.Error()
}

// sendCommit sends node's clone of project what tips lack there, as a bundle in pieces.
func (r *Registry) sendCommit(node, project, top string, tips []string, file, send string) error {
	got, err := r.Call(node, "runner.lent.have", map[string]any{"project": project})
	if err != nil {
		return err
	}
	var have []string
	list, _ := got["have"].([]any)
	for _, h := range list {
		if s, ok := h.(string); ok {
			have = append(have, s)
		}
	}
	sent, err := lentrun.Bundle(top, tips, have, file)
	if err != nil || !sent {
		return err
	}
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	st, err := f.Stat()
	if err != nil {
		return err
	}
	buf := make([]byte, CopyChunk)
	for off := int64(0); off < st.Size(); {
		n, err := f.ReadAt(buf, off)
		if err != nil && !errors.Is(err, io.EOF) {
			return err
		}
		last := off+int64(n) >= st.Size()
		if _, err := r.Call(node, "runner.lent.put", map[string]any{"project": project, "send": send, "data": buf[:n],
			"first": off == 0, "last": last}); err != nil {
			return err
		}
		off += int64(n)
	}
	return nil
}

// AliveEvery is how often the caller of a run elsewhere hears that it still runs, output or not.
const AliveEvery = time.Minute

// streamRun starts the run on node and passes its output on to the caller in order, as it comes: the end notice, with gone set when
// the machine went away first; nil when the caller hung up, which stops the run there.
func (r *Registry) streamRun(c *rpc.Conn, node, name string, params map[string]any) map[string]any {
	var mu sync.Mutex
	var queue []map[string]any
	wake := make(chan struct{}, 1)
	push := func(n map[string]any) { // on the link's loop: the caller's slowness never holds it
		mu.Lock()
		queue = append(queue, n)
		mu.Unlock()
		select {
		case wake <- struct{}{}:
		default:
		}
	}
	gone := func() { push(map[string]any{"end": true, "gone": true, "home": name + " went away mid-run"}) }
	_, id, stop, err := r.Stream(node, "runner.lent.run", params, push, gone)
	if err != nil {
		return map[string]any{"home": "it could not start: " + err.Error()}
	}
	defer stop()
	alive := time.NewTicker(AliveEvery)
	defer alive.Stop()
	for {
		select {
		case <-wake:
		case <-alive.C:
			if !c.SendRaw([]byte(`{"jsonrpc":"2.0","method":"lease.run.alive","params":{}}`)) {
				return nil
			}
			continue
		case <-c.Done():
			return nil
		}
		mu.Lock()
		got := queue
		queue = nil
		mu.Unlock()
		for _, n := range got {
			if end, _ := n["end"].(bool); end {
				n["stream"] = id
				return n
			}
			if !sendRunOutput(c, n["fd"], n["data"]) {
				return nil
			}
		}
	}
}

func sendRunOutput(c *rpc.Conn, fd, data any) bool {
	line, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "lease.run.output",
		"params": map[string]any{"fd": fd, "data": data}})
	return err == nil && c.SendRaw(line)
}

// takePatch reads the changes of node's run stream into file, piece by piece.
func (r *Registry) takePatch(node, project, stream, file string) error {
	f, err := os.Create(file)
	if err != nil {
		return err
	}
	for off := 0; ; {
		got, err := r.Call(node, "runner.lent.patch", map[string]any{"project": project, "stream": stream, "offset": off})
		if err != nil {
			return errors.Join(err, f.Close())
		}
		data, err := base64.StdEncoding.DecodeString(fmt.Sprint(got["data"]))
		if err == nil {
			_, err = f.Write(data)
		}
		if err != nil {
			return errors.Join(err, f.Close())
		}
		off += len(data)
		if eof, _ := got["eof"].(bool); eof {
			return f.Close()
		}
	}
}
