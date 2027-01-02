package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
)

// agentCmd is `hl agent <name>`: what one agent is doing now, from agent.get, for any agent the caller can name (a teammate, another
// workspace's as workspace/name, a seat). With --log it is what happened to it instead. It reads only.
// Without --log the answer ends with its device, what is left of its account and what waits for it (whereLines).
func agentCmd(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--since"}, []string{"--log"}, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	name := p.pos[0]
	since, spanned := p.opt("--since")
	if spanned && !p.flags["--log"] {
		return wrongArgs("--since goes with --log")
	}
	if p.flags["--log"] {
		params := obj{"agent": name}
		if spanned {
			secs, err := timefmt.ParseSpan(since)
			if err != nil {
				return wrongArgs("--since is a span like 2h or 3d")
			}
			params["since"] = secs
		}
		return agentLog(c, name, params), true
	}
	v, err := c.Call("agent.get", obj{"agent": name})
	if err != nil {
		return readFailed(err, name), true
	}
	var agents []obj
	if got, err := c.Call("agents.list", obj{"status": true}); err == nil {
		agents = list(got, "agents")
	}
	if from := str(v, "hired_from"); from != "" { // a key: name the agent the seat is of, or say nothing of it
		v["hired_from"] = nil
		for _, a := range agents {
			if str(a, "key") == from {
				ws, _, _ := strings.Cut(name, "/") // a seat is of its own workspace's agent
				if ws == name {
					ws = ""
				} else {
					ws += "/"
				}
				v["hired_from"] = ws + str(a, "name")
			}
		}
	}
	var row obj // its agents.list status row, nil when not listed
	for _, a := range agents {
		if str(a, "key") == str(v, "key") {
			row = a
		}
	}
	turn := ""
	if t, ok := v["task"].(obj); ok {
		if got, err := c.Call("task.get", obj{"task": num(t, "id")}); err == nil {
			if turn = str(got, "acting"); turn == "" {
				turn = str(got, "to")
			}
		}
	}
	lines := append(agentLines(name, v, turn, time.Now().Unix()), whereLines(c, v, row)...)
	fmt.Println(textsafe.Text(strings.Join(lines, "\n")))
	return 0, true
}

// agentLines is agent.get's view as lines to read: the now line first, then its task, background work, what waits on a person, a
// handoff, and the time since its last activity when the now line does not say it. turn is who acts on its task now, "" when not known.
func agentLines(name string, v obj, turn string, now int64) []string {
	head := []string{name}
	if k := str(v, "kind"); k != "" {
		head = append(head, k)
	}
	if a := str(v, "account"); a != "" {
		if label := str(v, "account_label"); label != "" { // account is a key
			a = label
		}
		head = append(head, "on "+a)
	}
	if from := str(v, "hired_from"); from != "" {
		head = append(head, "seat of "+from)
	}
	out := []string{strings.Join(head, "   "), "now   " + nowLine(v, now)}
	if e := str(v, "config_error"); e != "" {
		out = append(out, "config error  "+textsafe.Oneline(e))
	}
	out = append(out, switchLines(v)...)
	if t, ok := v["task"].(obj); ok {
		line := fmt.Sprintf("task  T%d %s", num(t, "id"), str(t, "title"))
		if s, ok := v["steps"].(obj); ok {
			line += fmt.Sprintf("   steps %d/%d", num(s, "done"), num(s, "total"))
		}
		if turn != "" {
			line += "   turn " + turn
		}
		out = append(out, line)
	}
	if jobs := list(v, "background"); len(jobs) > 0 {
		out = append(out, "background")
		for _, j := range jobs {
			kind := str(j, "kind")
			if j["foreground"] == true {
				kind += " (turn waits on it)"
			}
			out = append(out, "  "+joinSet("  ", kind, textsafe.Oneline(str(j, "label")), since(j["since"], now)))
		}
	}
	if n, ok := v["needs_you"].(obj); ok {
		line := joinSet(" ", "needs you  "+str(n, "title"), "("+str(n, "kind")+")", since(n["since"], now))
		if t := str(n, "text"); t != "" {
			line += ": " + textsafe.Oneline(t)
		}
		out = append(out, line)
	}
	if h, ok := v["handoff"].(obj); ok {
		out = append(out, joinSet(" ", "handoff  "+str(h, "phase"), "("+str(h, "cause")+")", since(h["since"], now)))
	}
	if _, doing := v["doing"].(obj); !doing { // with a tool call the now line says when it began
		if at := lastActivity(v); at != 0 {
			out = append(out, "last activity "+timefmt.Ago(max(0, now-at))+" ago")
		}
	}
	return out
}

// nowLine is what an agent is doing now and since when, one line: its state and how long it has been in it, then the tool its turn
// calls, else what holds it, then what waits on a person and how much runs in the background. hl agent, hl team and hl task show
// print it the same way.
func nowLine(v obj, now int64) string {
	st, _ := v["status"].(obj)
	word := str(st, "state")
	if word == "" {
		word = str(v, "state")
	}
	line := strings.ToUpper(word)
	at := epoch(st["since"])
	if at == 0 {
		at = epoch(v["state_since"])
	}
	if at != 0 {
		line += " " + timefmt.Ago(max(0, now-at))
	}
	var parts []string
	_, handoff := v["handoff"].(obj)
	if d, ok := v["doing"].(obj); ok && word == "running" && !handoff {
		what := textsafe.Oneline(str(d, "text"))
		if ago := since(d["at"], now); ago != "" {
			what += ", " + ago + " ago"
		}
		parts = append(parts, what)
	} else if t := str(st, "text"); t != "" && !strings.EqualFold(t, word) && t != "working" && v["needs_you"] == nil &&
		str(st, "reason") != "background" && str(st, "reason") != "handoff" { // the parts below name those
		parts = append(parts, textsafe.Oneline(t))
	}
	if n, ok := v["needs_you"].(obj); ok {
		parts = append(parts, "needs you: "+str(n, "title"))
	}
	if h, ok := v["handoff"].(obj); ok {
		parts = append(parts, "handoff "+str(h, "phase"))
	}
	if jobs := list(v, "background"); len(jobs) > 0 {
		oldest := jobs[0]
		bg := "background: " + joinSet(" ", textsafe.Oneline(str(oldest, "label")), since(oldest["since"], now))
		if len(jobs) > 1 {
			bg += fmt.Sprintf(" (+%d more)", len(jobs)-1)
		}
		parts = append(parts, bg)
	}
	if len(parts) > 0 {
		line += " · " + strings.Join(parts, " · ")
	}
	return line
}

// joinSet is the words that are not empty, joined by sep.
func joinSet(sep string, words ...string) string {
	var set []string
	for _, w := range words {
		if w != "" {
			set = append(set, w)
		}
	}
	return strings.Join(set, sep)
}

// since is how long ago a wire Timestamp was, "" when it is none.
func since(ts any, now int64) string {
	at := epoch(ts)
	if at == 0 {
		return ""
	}
	return timefmt.Ago(max(0, now-at))
}

// lastActivity is the newest moment the view knows the agent did something: its state changing, its last tool call, a background
// job starting; 0 when it says none.
func lastActivity(v obj) int64 {
	at := epoch(v["state_since"])
	if d, ok := v["doing"].(obj); ok {
		at = max(at, epoch(d["at"]))
	}
	for _, j := range list(v, "background") {
		at = max(at, epoch(j["since"]))
	}
	return at
}

// switchLines say, for the model and the effort a change owes the running session, what it runs on now and when the new one applies.
func switchLines(v obj) []string {
	run, ok := v["running"].(obj)
	if !ok {
		return nil
	}
	sw, _ := run["switches"].(obj)
	var out []string
	for _, key := range []string{"model", "effort"} {
		when := str(sw, key)
		if when == "" {
			continue
		}
		now := "running " + str(run, key)
		if at := epoch(run["since"]); at != 0 {
			now += " since " + time.Unix(at, 0).Format("15:04")
		}
		after := "from its next fresh start"
		if when == "turn_end" {
			after = "switches when this turn ends, after its handoff note"
		}
		out = append(out, fmt.Sprintf("%s %s (%s; %s)", key, str(v, key), now, after))
	}
	return out
}
