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
	case stage == "copy" || stage == "send":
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
