package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
)

// The lines of `hl agent <name>` after what it does now: where its session runs, what its account has left, and what waits for it.

// deviceNames is each device's name by its node id, from node.status; none when it cannot be read.
func deviceNames(c *hlclient.Client) map[string]string {
	out := map[string]string{}
	if got, err := c.Call("node.status", nil); err == nil {
		for _, n := range list(got, "nodes") {
			out[str(n, "id")] = textsafe.Oneline(str(n, "name"))
		}
	}
	return out
}

// deviceName is node's name, its id when names has none.
func deviceName(names map[string]string, node string) string {
	if n := names[node]; n != "" {
		return n
	}
	return node
}

// placeLine is where an agent's session runs, from its agents.list status row, and where the daemon records it when that is another
// device.
func placeLine(row obj, names map[string]string) string {
	line := "device  no session open"
	if on := str(row, "session_on"); on != "" {
		line = "device  " + deviceName(names, on)
	}
	if rec := str(row, "recorded_on"); rec != "" {
		line += "   (recorded on " + deviceName(names, rec) + ")"
	}
	return line
}

// limitsLine is what is left of each limit of an account and when it resets, from its accounts.list row with usage.
func limitsLine(account obj) string {
	var parts []string
	for _, w := range list(account, "windows") {
		used, read := w["effective"].(float64) // null when the daemon trusts no figure: pct is then an old one
		at := num(w, "reset")
		if !read && at == 0 { // nothing is known of it: an account no usage was read of
			continue
		}
		part := str(w, "window") + " not read"
		if read {
			part = fmt.Sprintf("%s %d%% left", str(w, "window"), max(0, 100-int(used)))
		}
		if at > time.Now().Unix() {
			part += ", resets " + timefmt.Stamp(at, timefmt.Short)
		}
		parts = append(parts, part)
	}
	if len(parts) == 0 {
		return "account  limits not read"
	}
	return "account  " + strings.Join(parts, " · ")
}

// waitWords is one task that waits and why, as hl team and hl agent say it, from a row of task_waits.
func waitWords(w obj) string {
	return fmt.Sprintf("T%d waits: %s", num(w, "task"), textsafe.Oneline(str(w, "words")))
}

// queueLines are all the tasks that wait for an agent, each with its reason.
func queueLines(row obj) []string {
	var out []string
	for i, w := range list(row, "task_waits") {
		head := "       "
		if i == 0 {
			head = "queue  "
		}
		out = append(out, head+waitWords(w))
	}
	return out
}

// whereLines are the device, account and queue lines of the agent whose agent.get view is v and agents.list status row is row;
// without the row, or an account, that line is left out.
func whereLines(c *hlclient.Client, v, row obj) []string {
	var out []string
	if row != nil {
		out = append(out, placeLine(row, deviceNames(c)))
	}
	if account := str(v, "account"); account != "" {
		if got, err := c.Call("accounts.list", obj{"usage": true}); err == nil {
			for _, a := range list(got, "accounts") {
				if str(a, "name") == account {
					out = append(out, limitsLine(a))
				}
			}
		}
	}
	return append(out, queueLines(row)...)
}
