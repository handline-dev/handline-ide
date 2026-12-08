package nodes

import (
	"errors"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/protocol/rpc"
)

// A person's shells and command windows beside an agent whose folder is on a runner open there, with the runner's own host.

func (m remote) Shell(node, agent, cwd, title string) (string, error) {
	got, err := m.r.Quick(node, "runner.shell.open", map[string]any{"agent": agent, "folder": cwd, "title": title})
	return handleIn(got, err)
}

func (m remote) Run(node, agent, cwd, title, tag, command string, keepDone bool) (string, error) {
	command, err := m.r.forRunner(node, command)
	if err != nil {
		return "", err
	}
	// Quick: a person's command opens its window inside the write of their message
	got, err := m.r.Quick(node, "runner.run.open", map[string]any{"agent": agent, "folder": cwd, "title": title, "tag": tag,
		"command": command, "keep_done": keepDone})
	return handleIn(got, err)
}

// Windows is node's shell and command windows. An offline node is not waited on, nor one that left its terminals or its windows
// unanswered since its last heartbeat (terminals).
func (m remote) Windows(node string) (term.Windows, error) {
	if !m.r.State(node).Up {
		return term.Windows{}, errors.New(m.r.nodeName(node) + " is offline")
	}
	var w term.Windows
	_, err := m.r.terminals(node, func() ([]string, error) {
		got, err := m.r.Quick(node, "runner.windows", nil)
		if err == nil {
			w, err = windowsOf(got)
		}
		return nil, err
	})
	if err == nil && w.Shells == nil {
		err = errors.New(m.r.nodeName(node) + " did not say what windows it has")
	}
	return w, err
}

func (m remote) RunOutput(node, handle string, rows int) ([]string, error) {
	got, err := m.r.Quick(node, "runner.run.output", map[string]any{"handle": handle, "rows": rows})
	if err != nil {
		return nil, err
	}
	list, _ := got["rows"].([]any)
	out := make([]string, 0, len(list))
	for _, v := range list {
		s, _ := v.(string)
		out = append(out, s)
	}
	return out, nil
}

func handleIn(got map[string]any, err error) (string, error) {
	if err != nil {
		return "", err
	}
	h, _ := got["handle"].(string)
	if h == "" {
		return "", errors.New("the runner gave no handle")
	}
	return h, nil
}

// windowsOf reads a runner.windows answer.
func windowsOf(got map[string]any) (term.Windows, error) {
	shells, ok1 := got["shells"].(map[string]any)
	runs, ok2 := got["runs"].(map[string]any)
	if !ok1 || !ok2 {
		return term.Windows{}, errors.New("the runner listed no windows")
	}
	w := term.Windows{Shells: make(map[string]string, len(shells)), Runs: make(map[string]term.PaneRun, len(runs))}
	for h, v := range shells {
		w.Shells[h], _ = v.(string)
	}
	for h, v := range runs {
		r, _ := v.(map[string]any)
		tag, _ := r["tag"].(string)
		dead, _ := r["dead"].(bool)
		status, _ := rpc.AsInt(r["status"])
		at, _ := rpc.AsInt(r["dead_time"])
		w.Runs[h] = term.PaneRun{Tag: tag, Dead: dead, Status: int(status), DeadTime: at}
	}
	return w, nil
}
