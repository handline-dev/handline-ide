package main

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// moveWatchEvery is how often a founder's `hl workspace move` reads the workspace's stage while the move runs.
const moveWatchEvery = time.Second

// resolveMachine is the node id a machine word names: a node id as it is, or a machine's name as the app shows it (letter case aside).
// Otherwise the problem, naming the machines there are.
func resolveMachine(c *hlclient.Client, word string) (string, string) {
	got, err := c.Call("node.status", nil)
	if err != nil {
		return word, "" // the daemon's own answer for an unknown machine follows
	}
	var named []string
	var matches []string
	for _, n := range list(got, "nodes") {
		id, name := str(n, "id"), str(n, "name")
		if id == word {
			return id, ""
		}
		if strings.EqualFold(name, word) {
			matches = append(matches, id)
		}
		named = append(named, fmt.Sprintf("%s (%s)", textsafe.Oneline(name), id))
	}
	if len(matches) == 1 {
		return matches[0], ""
	}
	why := "no machine called " + textsafe.Oneline(word)
	if len(matches) > 1 {
		why = textsafe.Oneline(word) + " names more than one machine: use its node id"
	}
	return word, fmt.Sprintf("%s. The machines are: %s", why, strings.Join(named, ", "))
}

// prepareMove is what `hl workspace move` does before the call: the machine by its name, and a watch that prints each stage of the move
// as the workspace row says it, until the call ends. An agent's call makes a card at once and ends before any stage.
func prepareMove(c *hlclient.Client, params map[string]any) (func(), string) {
	machine, _ := params["machine"].(string)
	id, problem := resolveMachine(c, machine)
	if problem != "" {
		return nil, problem
	}
	params["machine"] = id
	workspace, _ := params["workspace"].(string)
	stop, done := make(chan struct{}), make(chan struct{})
	var once sync.Once
	go func() {
		defer close(done)
		last := ""
		for {
			select {
			case <-stop:
				return
			case <-time.After(moveWatchEvery):
			}
			got, err := c.Call("workspaces.list", nil)
			if err != nil {
				continue
			}
			for _, w := range list(got, "workspaces") {
				if str(w, "key") != workspace && str(w, "name") != workspace {
					continue
				}
				if m, ok := w["moving"].(map[string]any); ok { // an obj is a map[string]any
					if text := stageLine(m); text != last {
						last = text
						fmt.Println(text)
					}
				}
			}
		}
	}()
	return func() {
		once.Do(func() { close(stop) })
		<-done
	}, ""
}

// stageLine is a move's stage and its true count in words: `wait: agents 3 of 5 (still in a turn: bob)`, `send: 1.2 of 4.0 GB`.
func stageLine(m obj) string {
	stage := str(m, "stage")
	done, total := num(m, "done"), num(m, "total")
	var count string
	switch {
	case total == 0:
	case stage == "send":
		count = fmt.Sprintf("%.1f of %.1f GB", float64(done)/1e9, float64(total)/1e9)
	default:
		unit := map[string]string{"wait": "agents", "clone": "folders", "place": "worktrees"}[stage]
		count = strings.TrimSpace(fmt.Sprintf("%s %d of %d", unit, done, total))
	}
	var names []string
	for _, w := range strs(m, "waiting") {
		names = append(names, textsafe.Oneline(w))
	}
	out := stage
	if count != "" {
		out += ": " + count
	}
	if len(names) > 0 {
		out += " (still in a turn: " + strings.Join(names, ", ") + ")"
	}
	return out
}

// moveFollowLimit is how long hl follows a move whose call the daemon never answered; moveStartWait is how long it looks for the
// move's record before it takes it that the call was lost before the move began.
const (
	moveFollowLimit = 2 * time.Hour
	moveStartWait   = 30 * time.Second
)

// followMove is a move's end, read from the workspace's last action once hl gave up waiting for the call: the move goes on in the
// daemon, so it waits for the record to end and gives what it said (found is false when no move began since the call).
func followMove(c *hlclient.Client, params map[string]any, since time.Time) (bool, string, bool) {
	workspace, _ := params["workspace"].(string)
	began, seen := time.Now(), false
	for time.Since(began) < moveFollowLimit {
		if last, ok := lastMove(c, workspace, since); ok {
			seen = true
			if str(last, "state") != "running" {
				return str(last, "state") == "done", str(last, "said"), true
			}
		} else if !seen && time.Since(began) > moveStartWait {
			return false, "", false
		}
		time.Sleep(moveWatchEvery)
	}
	return false, "", false
}

// lastMove is the last action of the workspace's move when it began at or after since (a second's slack for the daemon's clock).
func lastMove(c *hlclient.Client, workspace string, since time.Time) (obj, bool) {
	got, err := c.Call("workspaces.list", nil)
	if err != nil {
		return nil, false
	}
	for _, w := range list(got, "workspaces") {
		if str(w, "key") != workspace && str(w, "name") != workspace {
			continue
		}
		if last, ok := w["last_action"].(map[string]any); ok && int64(num(last, "started_at")) >= since.Unix()-1 {
			return last, true
		}
	}
	return nil, false
}
