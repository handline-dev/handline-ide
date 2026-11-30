package main

import (
	"strconv"

	"github.com/handline/handline/go/internal/hlclient"
)

// taskOK is hl task ok: the agent that made a task Ready records the founder's "OK, merge" from their comment on it (--comment <id>).
func taskOK(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--comment"}, nil, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return 0, false
	}
	params := map[string]any{"task": tid}
	if v, given := p.opt("--comment"); given {
		mid, err := strconv.Atoi(v)
		if err != nil || mid <= 0 {
			return 0, false
		}
		params["comment"] = mid
	}
	mutating(c, "ok")
	return said(c.Write("task.ok", params)), true
}
