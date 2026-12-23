package reads

import (
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/taskboard/requestref"
)

// KindMacAsk is the For you kind of a row of macOS permission windows.
const KindMacAsk = "macos"

// macOpen is the rows with a window still up.
const macOpen = "EXISTS (SELECT 1 FROM macos_ask_items i WHERE i.ask_id = a.id AND i.state = 'waiting')"

// macAsks are the rows of macOS permission windows that match where (on the row as a), oldest first, as the contract's MacAsk.
func (e *Env) macAsks(where sqltext.SQL, args ...any) ([]map[string]any, error) {
	rows, err := query(e.DB, "SELECT a.* FROM macos_asks a WHERE "+where+" ORDER BY a.since, a.id", args...)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	own := e.ownMachine()
	var out []map[string]any
	for _, r := range rows {
		items, err := query(e.DB, "SELECT name, state, at FROM macos_ask_items WHERE ask_id = ? ORDER BY at, msg", r.i("id"))
		if err != nil {
			return nil, err
		}
		asks := make([]map[string]any, 0, len(items))
		for _, it := range items {
			asks = append(asks, map[string]any{"name": it.str("name"), "state": it.str("state"), "at": ts(it["at"])})
		}
		machine, err := db.NodeName(e.DB, r.str("node"), own)
		if err != nil {
			return nil, err
		}
		if machine == "" {
			machine = sysres.MachineName()
		}
		var agent, task any
		if r.set("agent") {
			agent = r.str("agent")
		}
		if r.set("task_id") {
			task = r.i("task_id")
		}
		out = append(out, map[string]any{"id": strconv.FormatInt(r.i("id"), 10), "node": r.str("node"), "machine": machine, "agent": agent,
			"task": task, "command": r.str("command"), "since": ts(r["since"]), "ended": r.i("ended") != 0, "asks": asks})
	}
	return out, nil
}

// openMacAsk is agent's newest row with a window still up, nil for none (AgentDetail.macos_ask).
func (e *Env) openMacAsk(agent string) (any, error) {
	rows, err := e.macAsks("a.agent = ? AND "+macOpen, agent)
	if err != nil || len(rows) == 0 {
		return nil, err
	}
	return rows[len(rows)-1], nil
}

// macAsksFor are the open rows waiting on the person the reads are for: an agent's for the person its prompts go to, one of no agent
// for an owner.
func (e *Env) macAsksFor(owner bool) ([]map[string]any, error) {
	rows, err := e.macAsks(macOpen)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, r := range rows {
		agent, _ := r["agent"].(string)
		if agent == "" {
			if owner {
				out = append(out, r)
			}
			continue
		}
		whose, err := requestref.PromptPerson(e.DB, agent)
		if err != nil {
			return nil, err
		}
		if whose == e.person() {
			out = append(out, r)
		}
	}
	return out, nil
}

// macAskTitle is what a row asks for: the names of its windows still up, else of all.
func macAskTitle(r map[string]any) string {
	var up, all []string
	for _, a := range r["asks"].([]map[string]any) {
		n := a["name"].(string)
		all = append(all, n)
		if a["state"] == "waiting" {
			up = append(up, n)
		}
	}
	if len(up) > 0 {
		return strings.Join(up, ", ")
	}
	return strings.Join(all, ", ")
}

// macAskNotice is the notice of an open row: "<agent> · T<n>" over "macOS asks for <what> on <machine>".
func (e *Env) macAskNotice(id string) (title, body string, err error) {
	rows, err := e.macAsks("a.id = ?", id)
	if err != nil || len(rows) == 0 {
		return "", "", err
	}
	r := rows[0]
	agent, _ := r["agent"].(string)
	var who []string
	if agent != "" {
		who = append(who, e.said(agent, ""))
	}
	if t, ok := r["task"].(int64); ok {
		who = append(who, "T"+strconv.FormatInt(t, 10))
	}
	title = strings.Join(who, " · ")
	if title == "" {
		title = "macOS window"
	}
	return title, "macOS asks for " + macAskTitle(r) + " on " + r["machine"].(string), nil
}
