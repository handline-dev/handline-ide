package runner

import (
	"crypto/sha256"
	"fmt"
	"maps"
	"path/filepath"
	"slices"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/attachments"
)

// uploadParam is, for each forwarded call that names files of the agent's own disk, the param that lists their paths: the master reads
// them, so they must be on its disk first.
var uploadParam = map[string]string{"say": "files", "task.handoff": "files", "task.comment.add": "files", "task.done": "shots"}

// uploadNamed sends the master the files the call names, read here under the places the master allows an agent's files from (the
// agent's folder, the scratch folder and its worktree), and answers params with each path the one they have there, a finish's answer
// that names one by its path too. Each file keeps its name in a folder of its own, named by its content: a call sent again names the
// same paths.
func (r *Runner) uploadNamed(l *rpc.Link, agent, name string, params map[string]any) (map[string]any, error) {
	key := uploadParam[name]
	list, _ := params[key].([]any)
	if key == "" || len(list) == 0 {
		return params, nil
	}
	r.mu.Lock()
	s := r.sessions[agent]
	r.mu.Unlock()
	roots := []string{paths.ScratchRoot()}
	if s.Agent != "" {
		roots = append(roots, filepath.Join(r.cfg.Home, s.Agent))
	}
	if s.Folder != "" {
		roots = append(roots, s.Folder)
	}
	if len(list) > attachments.MaxPerMessage {
		return nil, rpc.BadParam(fmt.Sprintf("a call takes at most %d files", attachments.MaxPerMessage), key)
	}
	var files []homefiles.File
	var named, asked []string
	for i, v := range list {
		p, _ := v.(string)
		b, err := attachments.ReadUnder(p, roots, attachments.MaxVideo, "file", key)
		if err != nil {
			return nil, err
		}
		sum := sha256.Sum256(b)
		rel := fmt.Sprintf("%x-%d/%s", sum[:8], i, filepath.Base(p))
		files = append(files, homefiles.File{Path: rel, Data: b, Mode: 0o600})
		named, asked = append(named, rel), append(asked, p)
	}
	dir := ""
	for _, m := range homefiles.Messages(files, nil) {
		m["agent"] = agent
		got, err := l.Call("node.agent_upload", m, hlclient.Quick)
		if err != nil {
			return nil, err
		}
		dir, _ = got["dir"].(string)
	}
	if dir == "" {
		return nil, rpc.Refused("the main computer did not take the files", "master", "")
	}
	out := make(map[string]any, len(params))
	for k, v := range params {
		out[k] = v
	}
	moved := make([]any, len(named))
	for i, rel := range named {
		moved[i] = filepath.Join(dir, rel)
	}
	out[key] = moved
	if answers, ok := params["answers"].([]any); ok {
		out["answers"] = movedAnswers(answers, asked, moved)
	}
	return out, nil
}

// movedAnswers is a finish's answers, a picture named by the path of one of the files sent up (asked) now by the path it has there.
func movedAnswers(answers []any, asked []string, moved []any) []any {
	out := make([]any, len(answers))
	for i, v := range answers {
		out[i] = v
		a, ok := v.(map[string]any)
		if !ok {
			continue
		}
		picture, _ := a["picture"].(string)
		if at := slices.Index(asked, picture); picture != "" && at >= 0 {
			a = maps.Clone(a)
			a["picture"] = moved[at]
			out[i] = a
		}
	}
	return out
}
