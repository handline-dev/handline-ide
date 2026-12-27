package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/taskboard/attachments"
)

// waitMax is how long the daemon holds one waiting call at most; a longer wait asks again. waitDefault is a --wait's own limit.
const (
	waitMax     = 600
	waitDefault = 600
)

// nameCol is how wide a column of agent names has to be: the longest name and two spaces, 12 at least.
func nameCol(names []string) int {
	w := 12
	for _, n := range names {
		w = max(w, len([]rune(n))+2)
	}
	return w
}

func pad(s string, w int) string {
	if n := len([]rune(s)); n < w {
		return s + strings.Repeat(" ", w-n)
	}
	return s
}

// withdraw takes back a request of the caller's own before it is delivered.
func withdraw(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--reason"}, nil, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	id, ok := requestArg(p.pos[0])
	if !ok {
		return 0, false
	}
	reason, hasReason := p.opt("--reason")
	if hasReason && reason == "" {
		fmt.Println("--reason was given empty; type one or leave the flag off")
		return 1, true
	}
	c.NoteVerbChain([]string{"withdraw", ""})
	if c.AskingAgent() == "" {
		fmt.Println(hlclient.WhoRefusal("withdraw"))
		return 1, true
	}
	params := map[string]any{"id": id}
	if hasReason {
		params["reason"] = reason
	}
	return said(c.Write("request.withdraw", params)), true
}

// inbox shows an agent's queue head, or with --all its history; the founder's is the mailbox.
func inbox(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--timeout"}, []string{"--all", "--wait"}, nil)
	if !ok || len(p.pos) > 1 {
		return 0, false
	}
	timeout := waitDefault
	if v, has := p.opt("--timeout"); has {
		if timeout, ok = integer(v); !ok {
			return 0, false
		}
	}
	agent := ""
	if len(p.pos) == 1 {
		agent = p.pos[0]
	} else {
		agent = c.AskingAgent()
	}
	if agent == "" {
		if hlclient.Agent() != "" {
			fmt.Println(hlclient.WhoRefusal("read the inbox"))
		} else {
			fmt.Println("cannot tell whose inbox this is: HANDLINE_AGENT is unset and this is not an interactive shell. Name the agent.")
		}
		return 1, true
	}
	caller := c.AskingAgent()
	if caller == "" {
		fmt.Println(refusedListing())
		return 1, true
	}
	all, wait := p.flags["--all"], p.flags["--wait"]
	params := map[string]any{"whose": agent, "all": all}
	got, err := c.Call("inbox.queue", params)
	var since int64
	if err == nil && wait {
		since = num(got, "newest")
		for left := timeout; left > 0; {
			hold := min(left, waitMax)
			q := map[string]any{"whose": agent, "all": all, "since": since, "wait_s": hold}
			if got, err = c.Call("inbox.queue", q); err != nil || num(got, "newest") > since {
				break
			}
			left -= hold
		}
	}
	if err != nil {
		var rpcErr *hlclient.RPCError
		if errors.As(err, &rpcErr) {
			fmt.Println(err)
		} else {
			fmt.Fprintf(os.Stderr, "could not read the inbox: %v\n", err)
		}
		return 1, true
	}
	if wait && num(got, "newest") <= since {
		fmt.Fprintf(os.Stderr, "nothing after %ds: nothing new for %s\n", timeout, agent)
		return 0, true
	}
	if agent == hlclient.Human {
		humanInbox(got, all)
		return 0, true
	}
	if all {
		hist := list(got, "history")
		if len(hist) == 0 {
			fmt.Printf("%s: inbox empty\n", agent)
			return 0, true
		}
		fmt.Printf("%d total. `hl read <id>` shows one whole.\n", len(hist))
		for _, r := range hist {
			fmt.Printf("%-12s from %s %s depth=%d %s\n", str(r, "name"), pad(str(r, "requester"), 12), pad(str(r, "state"), 9),
				num(r, "chain_depth"), textsafe.Oneline(str(r, "line")))
		}
		return 0, true
	}
	head, _ := got["head"].(map[string]any)
	held := heldLines(list(got, "on_hold"))
	if fresh, _ := got["fresh_held"].(map[string]any); head == nil && fresh != nil {
		held = fmt.Sprintf("%s waits for a new session: it reaches you there, after your current task is done or handed on.\n", str(fresh, "name")) + held
	}
	if head == nil {
		if held == "" {
			fmt.Printf("%s: inbox empty\n", agent)
		} else {
			fmt.Printf("%s: nothing to act on now\n%s", agent, held)
		}
		return 0, true
	}
	fmt.Printf("%s from %s  depth=%d\n\n", str(head, "name"), str(head, "requester"), num(head, "chain_depth"))
	body := str(head, "body")
	if body == "" {
		body = "(empty)"
	}
	fmt.Println(textsafe.Text(body))
	if more := str(head, "more_waiting_line"); more != "" {
		fmt.Printf("\n%s\n", textsafe.Oneline(more))
	}
	if held != "" {
		fmt.Printf("\n%s", held)
	}
	fmt.Printf("\n%s. `hl inbox --all` shows the whole queue and its history.\n", textsafe.Oneline(str(head, "how_to_close")))
	// Only a look at one's own queue counts as being told.
	if agent == caller {
		if ok, why := c.Write("inbox.mark_read", map[string]any{"ids": []any{num(head, "id")}}); !ok {
			fmt.Fprintf(os.Stderr, "%s is shown but not marked read: %s\n", str(head, "name"), why)
		}
	}
	return 0, true
}

func refusedListing() string {
	if hlclient.Agent() != "" {
		return hlclient.WhoRefusal("list") + ", so nothing is listed"
	}
	return "cannot tell who is asking: HANDLINE_AGENT is unset and this is not an interactive shell, so nothing is listed."
}

// humanInbox is the founder's mailbox.
func humanInbox(got map[string]any, showAll bool) {
	lines := list(got, "lines")
	if len(lines) == 0 && !showAll {
		fmt.Println("nothing needs you")
		return
	}
	fmt.Printf("%d waiting. `hl read <id>` shows one whole.\n", num(got, "waiting"))
	for _, m := range lines {
		mark := "."
		if m["decision"] == true {
			mark = "!"
		}
		behind := ""
		if u := num(m, "unread"); u > 1 {
			behind = fmt.Sprintf(" (+%d)", u-1)
		}
		fmt.Printf("%s %-12s %s %s %s%s\n", mark, str(m, "name"), pad(str(m, "from"), 12), pad(str(m, "kind"), 9), textsafe.Oneline(str(m, "line")), behind)
	}
	fmt.Println("`hl say <who> --parent <id> \"<text>\"` replies to one, in its thread.")
	if showAll {
		dealt := list(got, "dealt")
		fmt.Printf("\n%d most recent, already dealt with:\n", len(dealt))
		for _, r := range dealt {
			arrow := "←"
			if r["outgoing"] == true {
				arrow = "→"
			}
			fmt.Printf("  %-12s %s %s %s %s\n", str(r, "name"), arrow, pad(str(r, "agent"), 12), pad(str(r, "state"), 9), textsafe.Oneline(str(r, "line")))
		}
	}
}

var neverAnswered = map[string]string{"denied": "refused", "withdrawn": "withdrawn", "replaced": "replaced"}

func settled(state string) bool {
	_, never := neverAnswered[state]
	return never || state == "landed"
}

// read prints one request whole, with its answer.
func read(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--timeout"}, []string{"--wait"}, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	id, ok := requestArg(p.pos[0])
	if !ok {
		return 0, false
	}
	timeout := waitDefault
	if v, has := p.opt("--timeout"); has {
		if timeout, ok = integer(v); !ok {
			return 0, false
		}
	}
	wait := p.flags["--wait"]
	left := 0
	if wait {
		left = timeout
	}
	var row map[string]any
	for {
		hold := min(left, waitMax)
		var err error
		row, err = c.Call("request.read", map[string]any{"id": id, "wait_s": hold})
		if err != nil {
			var rpcErr *hlclient.RPCError
			if errors.As(err, &rpcErr) && rpcErr.Code == "not_found" {
				fmt.Printf("no message %v\n", id)
			} else {
				fmt.Fprintf(os.Stderr, "could not read %v: %v\n", id, err)
			}
			return 1, true
		}
		left -= hold
		if settled(str(row, "state")) || left <= 0 {
			break
		}
	}
	if wait && !settled(str(row, "state")) {
		fmt.Fprintf(os.Stderr, "nothing after %ds: %v has no answer yet\n", timeout, id)
		return 1, true
	}
	when := str(row, "created")
	if ts, err := time.Parse(time.RFC3339, when); err == nil {
		when = timefmt.Stamp(ts.Unix(), "2006-01-02 15:04")
	}
	fmt.Printf("%s  %s → %s  %s  %s  %s\n", str(row, "name"), str(row, "requester"), str(row, "target"), str(row, "kind"), str(row, "state"), when)
	if parent, ok := row["parent"].(map[string]any); ok {
		line := ""
		if l := str(parent, "line"); l != "" {
			line = ": " + textsafe.Oneline(l)
		}
		fmt.Printf("in reply to %s%s\n", str(parent, "name"), line)
	}
	fmt.Printf("depth %d\n\n", num(row, "chain_depth"))
	body := str(row, "body")
	if body == "" {
		body = "(empty)"
	}
	fmt.Println(textsafe.Text(body))
	lines := pathLines(list(row, "parts"), "")
	for _, r := range list(row, "refs") {
		lines = append(lines, attachments.PathRefLine(len(lines)+1, attachments.PathRef{Path: textsafe.Oneline(str(r, "path")), Folder: r["folder"] == true}))
	}
	for _, l := range lines {
		fmt.Println(l)
	}
	if ans := str(row, "answer"); ans != "" {
		if h, never := neverAnswered[str(row, "state")]; never {
			fmt.Printf("\n--- %s ---\n", h)
		} else {
			fmt.Printf("\n--- reply from %s ---\n", str(row, "target"))
		}
		fmt.Println(textsafe.Text(ans))
	}
	return 0, true
}

// teamList shows who the caller may ask and what they are doing, under their groups' names when there are groups.
func teamList(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--agent"}, nil, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	me, _ := p.opt("--agent")
	if me == "" {
		me = c.AskingAgent()
	}
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("ask"))
		return 1, true
	}
	got, err := c.Call("team.get", nil)
	if err != nil {
		fmt.Printf("could not read the team: %v\n", err)
		return 1, true
	}
	self := "" // me's key: the agent named me in team.get, or for an agent asking for itself its key from whoami
	for _, a := range list(got, "agents") {
		if str(a, "name") == me || str(a, "key") == me {
			self = str(a, "key")
		}
	}
	if who, err := c.Call("whoami", nil); self == "" && err == nil {
		if caller, ok := who["caller"].(map[string]any); ok && str(caller, "kind") == "agent" {
			self = str(caller, "name")
		}
	}
	lines := map[string]map[string]any{}
	if got, err := c.Call("agents.list", map[string]any{"status": true}); err != nil {
		fmt.Fprintf(os.Stderr, "could not read what they are doing: %v\n", err)
	} else {
		for _, a := range list(got, "agents") {
			lines[str(a, "key")] = a
		}
	}
	contacts := map[string]bool{} // each workspace's lead, which takes the work that comes from other workspaces
	var groups []obj              // every workspace's groups, in order
	if got, err := c.Call("workspaces.list", nil); err == nil {
		for _, w := range list(got, "workspaces") {
			if l := str(w, "lead"); l != "" {
				contacts[l] = true
			}
			groups = append(groups, list(w, "groups")...)
		}
	}
	var rows []groupRow
	var names []string
	seats := seatsAtWork(lines)
	for _, a := range list(got, "agents") {
		k := str(a, "key")
		if k == self {
			me = str(a, "name")
			continue
		}
		if str(lines[k], "hired_from") != "" {
			continue // a seat is its agent's: work given to it goes to the agent
		}
		rel := "peer"
		if contacts[k] {
			rel = "contact"
		}
		in := num(lines[k], "group")
		if !slices.ContainsFunc(groups, func(t obj) bool { return num(t, "id") == in }) {
			in = 0
		}
		rows = append(rows, groupRow{str(a, "name"), rel, doing(lines[k]) + seats[k], in})
		names = append(names, str(a, "name"))
	}
	w := nameCol(names)
	mine := ""
	if i := slices.IndexFunc(groups, func(t obj) bool { return num(t, "id") == num(lines[self], "group") }); i >= 0 {
		mine = ", in group " + textsafe.Oneline(str(groups[i], "name"))
	}
	fmt.Printf("you are %s%s\n", me, mine)
	if len(rows) > 0 {
		fmt.Println("\nyour workspace:")
		printGroups(rows, groups, w)
	} else {
		fmt.Println("\nno one else is in your workspace.")
	}
	var people, spaces []string
	for _, p := range list(got, "people") {
		people = append(people, str(p, "name"))
	}
	for _, ws := range list(got, "workspaces") {
		spaces = append(spaces, str(ws, "name"))
	}
	if len(people) > 0 {
		fmt.Printf("\npeople: %s\n", strings.Join(people, ", "))
	}
	if len(spaces) > 0 {
		fmt.Printf("other workspaces (their lead receives what you send): %s\n", strings.Join(spaces, ", "))
	}
	if got, err := c.Call("lease.get", nil); err == nil {
		fmt.Print(leaseText(got))
	}
	fmt.Println("\n`hl task new --assign <name> -t <time> \"<title>\" \"<body>\"` gives one work, and `hl say <name> \"...\"` sends a message. " +
		"A task is the only way to give an agent work:\na subagent is for research or review inside your own task.")
	return 0, true
}

// groupRow is one agent as hl team lists it; group is 0 for none.
type groupRow struct {
	name, rel, doing string
	group            int64
}

// printGroups prints the agents in no group, then each group's under its name; w is the width of the names' column.
func printGroups(rows []groupRow, groups []obj, w int) {
	under := func(group int64, indent string) {
		for _, r := range rows {
			if r.group == group {
				fmt.Printf("%s%s%s%s\n", indent, pad(r.name, w), pad(r.rel, 12), r.doing)
			}
		}
	}
	under(0, "  ")
	for _, t := range groups {
		id := num(t, "id")
		if slices.ContainsFunc(rows, func(r groupRow) bool { return r.group == id }) {
			fmt.Printf("  %s\n", textsafe.Oneline(str(t, "name")))
			under(id, "    ")
		}
	}
}

// seatsAtWork is, by agent key, how many of its seats are at work and on which tasks (" (+2: T5, T7)"), from agents.list rows.
func seatsAtWork(lines map[string]map[string]any) map[string]string {
	tasks := map[string][]int64{}
	for _, l := range lines {
		from := str(l, "hired_from")
		if at := num(l, "hired_for"); from != "" && at != 0 {
			tasks[from] = append(tasks[from], at)
		}
	}
	out := map[string]string{}
	for k, ids := range tasks {
		slices.Sort(ids)
		refs := make([]string, len(ids))
		for i, id := range ids {
			refs[i] = fmt.Sprintf("T%d", id)
		}
		out[k] = fmt.Sprintf(" (+%d: %s)", len(ids), strings.Join(refs, ", "))
	}
	return out
}

// doing is one line on what an agent is doing, from its agents.list status line ("?" when the daemon gave none): its now line, then
// what waits for it.
func doing(line map[string]any) string {
	if line == nil {
		return "?"
	}
	if line["has_repo"] != true && line["has_terminal"] != true {
		return "never started - no repo"
	}
	if line["started"] != true {
		return "never started"
	}
	state := nowLine(line, time.Now().Unix())
	if n := num(line, "unreached"); n != 0 {
		state += fmt.Sprintf(" · %d waiting", n)
	}
	if waits := list(line, "task_waits"); len(waits) > 0 {
		state += fmt.Sprintf(" · T%d waits: %s", num(waits[0], "task"), textsafe.Oneline(str(waits[0], "words")))
		if len(waits) > 1 {
			state += fmt.Sprintf(" (+%d more)", len(waits)-1)
		}
	}
	if w := str(line, "wake_wait_reason"); w != "" {
		state += " · " + textsafe.Oneline(w)
	}
	if st, _ := line["status"].(obj); line["has_terminal"] != true && str(st, "state") != "off" { // off says no terminal
		state += " · no terminal yet"
	}
	return state
}

// heldLines are the queued requests whose task waits on another, a line each: they come to the head once that ends.
func heldLines(rows []obj) string {
	var b strings.Builder
	for _, w := range rows {
		on := []string{}
		for _, v := range anyList(w["on"]) {
			on = append(on, fmt.Sprintf("T%v", v))
		}
		what := str(w, "name")
		if t := num(w, "task"); t != 0 {
			what += fmt.Sprintf(" (T%d)", t)
		}
		if len(on) == 0 {
			fmt.Fprintf(&b, "%s waits on an ask of yours\n", what)
		} else {
			fmt.Fprintf(&b, "%s waits on %s\n", what, strings.Join(on, ", "))
		}
	}
	return b.String()
}
