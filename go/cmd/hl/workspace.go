package main

import (
	"fmt"
	"path/filepath"

	"github.com/handline/handline/go/internal/hlclient"
)

// workspaceCmd is `hl workspace new|rename|delete`; add-folder, remove-folder and move are in asks.go. An agent's call the daemon does not
// let it make alone becomes a card for the owner.
func workspaceCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	sub, rest := args[0], args[1:]
	c.NoteVerbChain([]string{"workspace", sub})
	var method string
	params := map[string]any{}
	switch sub {
	case "new":
		p, ok := parse(rest, []string{"--folder"}, nil, nil)
		if !ok || len(p.pos) > 1 {
			return 0, false
		}
		folder, _ := p.opt("--folder")
		if folder == "~" {
			folder = "~/"
		}
		abs, err := filepath.Abs(expandHome(folder)) // relative to where hl is typed, not the daemon's folder
		if err != nil {
			return wrongArgs("the current folder cannot be read: %v", err)
		}
		method, params["folder"] = "workspace.create", abs
		if len(p.pos) == 1 {
			params["name"] = p.pos[0] // else the folder's name, the daemon's pick
		}
	case "rename":
		p, ok := parse(rest, []string{"--to"}, nil, nil)
		if !ok || len(p.pos) < 1 || len(p.pos) > 2 {
			return 0, false
		}
		to, has := p.opt("--to")
		if len(p.pos) == 2 && !has {
			to, has = p.pos[1], true // hl workspace rename <workspace> <name>
		} else if len(p.pos) != 1 {
			return 0, false
		}
		if !has || to == "" {
			return wrongArgs("the new name is missing: hl workspace rename <workspace> <name>")
		}
		method, params["workspace"], params["name"] = "workspace.set", p.pos[0], to
	case "delete":
		p, ok := parse(rest, []string{"--worktree"}, nil, nil)
		if !ok || len(p.pos) != 1 {
			return 0, false
		}
		if w, has := p.opt("--worktree"); has {
			if w != "save" && w != "force" {
				return wrongArgs("--worktree is save (commit and keep each worktree's work on its branch) or force (drop it)")
			}
			params["worktree"] = w
		}
		method, params["workspace"] = "workspace.delete", p.pos[0]
	default:
		return 0, false
	}
	ok, text, got := c.Written(method, params)
	if ok && sub == "new" {
		text = fmt.Sprintf("workspace %s: making it on the git checkout of %s and starting its coordinator (operation %s)", params["name"], params["folder"], line(got["operation"]))
		return said(ok, text), true
	}
	return askSaid(ok, text, got), true
}
