package main

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/taskboard/attachments"
	"github.com/handline/handline/go/taskboard/taskresult"
)

// The wire's JSON as decoded: an object's members, read loosely (a missing or mistyped member is its zero value).

type obj = map[string]any

func str(o obj, k string) string {
	switch v := o[k].(type) {
	case string:
		return v
	case nil:
		return ""
	default:
		return fmt.Sprint(v)
	}
}

func num(o obj, k string) int64 {
	f, _ := o[k].(float64)
	return int64(f)
}

func list(o obj, k string) []obj {
	items, _ := o[k].([]any)
	out := make([]obj, 0, len(items))
	for _, it := range items {
		if m, ok := it.(obj); ok {
			out = append(out, m)
		}
	}
	return out
}

func given(o obj, k string) bool { v, ok := o[k]; return ok && v != nil && v != "" && v != false }

// epoch is a wire Timestamp as seconds, 0 for none or one that does not parse.
func epoch(ts any) int64 {
	s, _ := ts.(string)
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return 0
	}
	return t.Unix()
}

func stamp(ts any) string { return timefmt.Stamp(epoch(ts), timefmt.DateTime) }

// readFailed prints why a read failed: a refusal as it is, else `could not read <what>`.
func readFailed(err error, what string) int {
	var refused *hlclient.RPCError
	if errors.As(err, &refused) {
		fmt.Println(refused.Error())
	} else {
		fmt.Printf("could not read %s: %v\n", what, err)
	}
	return 1
}

func commentList(c *hlclient.Client, tid int) int {
	t, err := c.Call("task.get", obj{"task": tid})
	if err != nil {
		return readFailed(err, fmt.Sprintf("T%d", tid))
	}
	comments := list(t, "comments")
	for _, m := range comments {
		edited := ""
		if given(m, "edited_at") {
			edited = ", edited " + stamp(m["edited_at"])
		}
		fmt.Printf("comment %s  %s  %s%s\n  %s\n", str(m, "id"), str(m, "author"), stamp(m["at"]), edited, str(m, "text"))
		for _, l := range fileLines(list(m, "files"), "  ") {
			fmt.Println(l)
		}
	}
	if len(comments) == 0 {
		fmt.Printf("T%d has no comments\n", tid)
	}
	return 0
}

func taskShow(c *hlclient.Client, args []string) (int, bool) {
	tid, ok := oneTask(args)
	if !ok {
		return 0, false
	}
	t, err := c.Call("task.get", obj{"task": tid})
	if err != nil {
		return readFailed(err, fmt.Sprintf("T%d", tid)), true
	}
	if s := str(t, "state"); s != "done" && s != "discarded" && str(t, "to") != "" {
		if v, err := c.Call("agent.get", obj{"agent": str(t, "to")}); err == nil { // a person holds it, or the read failed: no line
			line := nowLine(v, time.Now().Unix())
			if on, _ := v["task"].(obj); on != nil && num(on, "id") != int64(tid) { // what it does now is for another task
				line = fmt.Sprintf("on T%d: %s", num(on, "id"), line)
			}
			t[holderNowKey] = line
		}
	}
	// Titles, briefs and notes are other agents' text.
	fmt.Println(textsafe.Text(strings.Join(detailLines(t, float64(time.Now().UnixNano())/1e9, c.Home), "\n")))
	return 0, true
}

// detailLines is one task as lines to read; home is where the daemon keeps the screenshots.
func detailLines(t obj, now float64, home string) []string {
	// the assignee works the task; its owner is who it answers to (the wire's asker), named apart from the opener only when they differ
	owner := str(t, "asker")
	if owner == "" {
		owner = str(t, "from")
	}
	opened := ""
	if owner != str(t, "from") {
		opened = "   opened by " + str(t, "from")
	}
	head := fmt.Sprintf("state %s   assignee %s   owner %s%s   P%d", str(t, "state"), str(t, "to"), owner, opened, num(t, "priority"))
	if given(t, "parent") {
		head += fmt.Sprintf("   parent T%d", num(t, "parent"))
	}
	if tags := tagsOf(t); tags != "" {
		head += "   " + tags
	}
	out := []string{fmt.Sprintf("T%d  %s", num(t, "id"), str(t, "title")), head + "   created " + stamp(t["created"])}
	if box, ok := t["time"].(obj); ok {
		out = append(out, timeoutLines(box, now, waitsOn(t))...)
	}
	if line := spendLine(t); line != "" {
		out = append(out, line)
	}
	if given(t, "evidence") {
		out = append(out, fmt.Sprintf("done %s: %s", stamp(t["done"]), str(t, "evidence")))
	}
	if r, ok := t["result"].(obj); ok {
		out = append(out, resultLines(r, num(t, "id"), home)...)
	}
	if d, ok := t["discarded"].(obj); ok {
		reason := str(d, "reason")
		if reason == "" {
			reason = "no reason given"
		}
		line := fmt.Sprintf("discarded by %s: %s", str(d, "by"), reason)
		if w, _ := d["withdrew"].([]any); len(w) > 0 {
			line += fmt.Sprintf(" (withdrew %d open request%s)", len(w), map[bool]string{true: "s"}[len(w) > 1])
		}
		out = append(out, line)
	}
	if s := str(t, "state"); s != "done" && s != "discarded" {
		out = append(out, nowLines(t)...)
	}
	body := str(t, "body")
	if body == "" {
		body = "(none)"
	}
	if line := str(t, "summary"); line != "" {
		out = append(out, "", "summary", line)
	}
	out = append(out, "", "brief", body)
	out = append(out, pathLines(list(t, "body_parts"), "")...)
	out = append(out, doneLines(t)...)
	out = append(out, planLines(t)...)
	if comments := list(t, "comments"); len(comments) > 0 {
		out = append(out, "", "comments")
		for _, m := range comments {
			out = append(out, fmt.Sprintf("  comment %s  %s  %s\n    %s", str(m, "id"), str(m, "author"), stamp(m["at"]), str(m, "text")))
			out = append(out, pathLines(list(m, "parts"), "    ")...)
			out = append(out, fileLines(list(m, "files"), "    ")...)
		}
	}
	var rejects []string
	for _, r := range list(t, "timeline") {
		if str(r, "kind") == "reject" {
			rejects = append(rejects, fmt.Sprintf("  %s  %s\n    %s", stamp(r["at"]), str(r, "who"), str(r, "text")))
			rejects = append(rejects, pathLines(list(r, "parts"), "    ")...)
		}
	}
	if len(rejects) > 0 {
		out = append(append(out, "", "sent back"), rejects...)
	}
	if bs := list(t, "blockers"); len(bs) > 0 {
		out = append(out, "", "waiting on")
		for _, b := range bs {
			out = append(out, fmt.Sprintf("  T%d (%s)  %s", num(b, "task"), str(b, "owner"), str(b, "title")))
		}
	}
	// Why its waits ended: the notice that said so went to whoever held the task then, and the task keeps it for whoever reads it now.
	if gs := list(t, "gates"); len(gs) > 0 {
		out = append(out, "", "waited on (newest first)")
		for _, g := range gs {
			out = append(out, fmt.Sprintf("  T%d  %s: %s - %s  %s", num(g, "task"), str(g, "label"), strings.ReplaceAll(str(g, "result"), "_", " "),
				str(g, "evidence"), stamp(g["at"])))
		}
	}
	if ks := list(t, "subtasks"); len(ks) > 0 {
		out = append(out, "", "child tasks")
		for _, k := range ks {
			plan := ""
			if w := planWords[str(k, "plan_state")]; w != "" {
				plan = ", " + w
			}
			out = append(out, fmt.Sprintf("  T%d (%s, %s%s)  %s%s", num(k, "id"), str(k, "owner"), str(k, "state"), plan, str(k, "title"), coversNote(k)))
		}
	}
	if hs := list(t, "handoffs"); len(hs) > 0 {
		out = append(out, "", "handoffs")
		for _, h := range hs {
			out = append(out, fmt.Sprintf("  %s  %s -> %s\n    %s", stamp(h["at"]), str(h, "from"), str(h, "to"), str(h, "note")))
		}
	}
	if as := list(t, "assignments"); len(as) > 0 {
		out = append(out, "", "assignee and owner changes")
		for _, a := range as {
			out = append(out, fmt.Sprintf("  %s  %s %s -> %s, by %s", stamp(a["at"]), str(a, "what"), str(a, "from"), str(a, "to"), str(a, "by")))
		}
	}
	return out
}

// holderNowKey is where taskShow puts the holder's now line in the task it read; no wire member has the name.
const holderNowKey = "hl:holder_now"

// nowLines is where the task stands, ahead of its history: who holds it and whose turn it is, the open question by its comment,
// the founder's comments since it (since the holder's last comment when none is open), and the open child tasks and blockers.
func nowLines(t obj) []string {
	holder, acting := str(t, "to"), str(t, "acting")
	if acting == "" {
		acting = holder
	}
	out := []string{"", "now", "  holder " + holder + "   turn " + acting}
	if line := str(t, holderNowKey); line != "" {
		out = append(out, "  "+holder+" now: "+line)
	}
	var asked int64 // the comment the founder's comments are counted from
	if turns := list(t, "turns"); len(turns) > 0 {
		top := turns[len(turns)-1]
		q := "  open question to " + str(top, "agent") + " from " + str(top, "by")
		if given(top, "comment") {
			asked = num(top, "comment")
			q += fmt.Sprintf(": comment %d", asked)
		}
		out = append(out, q)
	}
	comments := list(t, "comments")
	if asked == 0 {
		for _, m := range comments {
			if str(m, "author") == holder {
				asked = num(m, "id")
			}
		}
	}
	var said []string
	for _, m := range comments {
		if num(m, "id") > asked && str(m, "author") == "human" {
			said = append(said, fmt.Sprint(num(m, "id")))
		}
	}
	if len(said) > 0 {
		out = append(out, "  founder since: comment "+strings.Join(said, ", "))
	}
	var kids []string
	for _, k := range list(t, "subtasks") {
		if s := str(k, "state"); s != "done" && s != "discarded" {
			kids = append(kids, fmt.Sprintf("T%d (%s, %s)", num(k, "id"), str(k, "owner"), s))
		}
	}
	if len(kids) > 0 {
		out = append(out, "  open children: "+strings.Join(kids, ", "))
	}
	var bs []string
	for _, b := range list(t, "blockers") {
		bs = append(bs, fmt.Sprintf("T%d (%s)", num(b, "task"), str(b, "owner")))
	}
	if len(bs) > 0 {
		out = append(out, "  waiting on: "+strings.Join(bs, ", "))
	}
	return out
}

// pathLines is where the images of a text's parts are stored, one line each as the daemon types them to an agent; only an agent's
// task.get carries a path.
func pathLines(parts []obj, indent string) []string {
	var out []string
	for _, p := range parts {
		img, _ := p["image"].(obj)
		if path := str(p, "path"); path != "" && img != nil {
			out = append(out, indent+attachments.Line(len(out)+1, path, str(img, "mime"), num(img, "bytes")))
		}
	}
	return out
}

func fileLines(files []obj, indent string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		where := str(f, "path")
		if where == "" {
			where = str(f, "name")
		}
		if f["gone"] == true {
			out[i] = fmt.Sprintf("%s[file %d: %s (gone)]", indent, i+1, str(f, "name"))
			continue
		}
		out[i] = indent + attachments.FileLine(i+1, where, str(f, "mime"), num(f, "bytes"))
	}
	return out
}

// resultLines are what the task's end kept: the commit and whether its repo's default branch had it, and the screenshots where the
// daemon keeps them (shots/T<n>/<k>.png under its home).
func resultLines(r obj, tid int64, home string) []string {
	var out []string
	if given(r, "commit") {
		where := "not on " + str(r, "branch")
		if r["landed"] == true {
			where = "on " + str(r, "branch")
		}
		out = append(out, fmt.Sprintf("commit %s (%s)", str(r, "commit"), where))
	}
	for _, s := range list(r, "shots") {
		out = append(out, fmt.Sprintf("shot %s (%d bytes)", taskresult.ShotFile(home, tid, int(num(s, "n"))), num(s, "bytes")))
	}
	return out
}

// waitsOn is what holds a task's clock: the founder when a question is open to them on it, else its open blockers and
// open children, each the founder holds marked so; "" for none.
func waitsOn(t obj) string {
	if w, _ := t["waiting"].(map[string]any); w != nil && w["on"] == "founder" { // the daemon's word: a question open to the founder
		return "human"
	}
	var on []string
	seen := map[int64]bool{}
	name := func(id int64, owner string) {
		if seen[id] {
			return
		}
		seen[id] = true
		if owner == "human" {
			on = append(on, fmt.Sprintf("T%d (human)", id))
		} else {
			on = append(on, fmt.Sprintf("T%d", id))
		}
	}
	for _, b := range list(t, "blockers") {
		name(num(b, "task"), str(b, "owner"))
	}
	for _, k := range list(t, "subtasks") {
		if s := str(k, "state"); s != "done" && s != "discarded" {
			name(num(k, "id"), str(k, "owner"))
		}
	}
	return strings.Join(on, ", ")
}

// spendLine is what the task cost, its subtasks' included, in API-equivalent dollars: "spent about $4.20 over 37 min: a $3.10, b $1.10",
// most spent first; "" when nothing was charged to it.
func spendLine(t obj) string {
	s, ok := t["spend"].(obj)
	if !ok {
		return ""
	}
	f := func(v any) float64 { x, _ := v.(float64); return x }
	by, _ := s["by_agent"].(obj)
	agents := make([]string, 0, len(by))
	for a := range by {
		agents = append(agents, a)
	}
	sort.Slice(agents, func(i, j int) bool {
		x, y := f(by[agents[i]]), f(by[agents[j]])
		return x > y || (x == y && agents[i] < agents[j])
	})
	parts := make([]string, len(agents))
	for i, a := range agents {
		parts[i] = fmt.Sprintf("%s $%.2f", a, f(by[a]))
	}
	return fmt.Sprintf("spent about $%.2f over %.0f min: %s", f(s["usd"]), f(s["minutes"]), strings.Join(parts, ", "))
}

// timeoutLines is the wire's `time` as the task page's lines; waits is waitsOn.
func timeoutLines(box obj, now float64, waits string) []string {
	line := "timeout " + timefmt.Span(num(box, "length_s"), false)
	if box["default"] == true {
		line += " (the default)"
	}
	if waits != "" && !given(box, "start") {
		return []string{line, "timeout paused: waiting on " + waits}
	}
	if given(box, "left_s") {
		return []string{line, fmt.Sprintf("paused, %s left", timefmt.Span(num(box, "left_s"), false))}
	}
	if !given(box, "start") {
		return []string{line + " - counts while the task is doing"}
	}
	second := "ends " + stamp(box["end"])
	if given(box, "overdue_since") {
		second += "   over by " + timefmt.Span(int64(math.Trunc(now-float64(epoch(box["overdue_since"])))), false)
		if told := num(box, "told"); told > 0 {
			second += fmt.Sprintf(", opener told %dx", told)
		}
	} else if given(box, "end") {
		second += "   " + timefmt.Span(int64(math.Trunc(float64(epoch(box["end"]))-now)), false) + " left"
	}
	return []string{line, second}
}

// tagsOf is a task's tags as hl prints them ("#fe #be"), "" for none.
func tagsOf(t obj) string {
	tags, _ := t["tags"].([]any)
	out := make([]string, len(tags))
	for i, tag := range tags {
		out[i] = "#" + fmt.Sprint(tag)
	}
	return strings.Join(out, " ")
}

func taskList(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--assign", "--owner", "--state", "--tag"}, []string{"--all", "--everyone"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params := obj{"all": p.flags["--all"], "everyone": p.flags["--everyone"], "limit": 200}
	// --assign narrows to who works the task (the wire's owner), --owner to who answers for it (the wire's reporter)
	assignee, hasAssign := p.opt("--assign")
	if hasAssign {
		params["owner"] = assignee
	}
	owner, hasOwner := p.opt("--owner")
	if hasOwner {
		params["reporter"] = owner
	}
	if tags := p.tags("--tag"); len(tags) > 0 { // every tag given: tasks that carry them all
		params["tags"] = tags
	}
	if state, given := p.opt("--state"); given {
		switch state {
		case "draft", "queued", "doing", "done", "discarded":
			params["state"] = state
		default:
			return 0, false
		}
	}
	var rows []obj
	var gaps obj
	for {
		params["reason_gaps"] = gaps == nil
		page, err := c.Call("tasks.list", params)
		var refused *hlclient.RPCError
		if errors.As(err, &refused) {
			fmt.Println(refused.Error())
			if (hasAssign || hasOwner) && !p.flags["--everyone"] {
				fmt.Println("`hl task list --everyone` shows every team's tasks")
			}
			return 1, true
		}
		if err != nil {
			fmt.Printf("could not read the tasks: %v\n", err)
			return 1, true
		}
		items := list(page, "items")
		rows = append(rows, items...)
		if gaps == nil {
			gaps, _ = page["reason_gaps"].(obj)
		}
		if page["more"] != true || len(items) == 0 {
			break
		}
		params["before"] = items[len(items)-1]["id"]
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if a, b := num(rows[i], "priority"), num(rows[j], "priority"); a != b {
			return a < b
		}
		return num(rows[i], "id") < num(rows[j], "id")
	})
	printBoard(rows)
	fmt.Printf("reason (last 30d): %d/%d retirements carry no reason, %d closures by sha, %d by request, %d by reason\n",
		num(gaps, "retirements_blank"), num(gaps, "retirements"), num(gaps, "closures_sha"),
		num(gaps, "closures_request"), num(gaps, "closures_reason"))
	return 0, true
}

// printBoard is each task, then the requests linked to it as they stand now.
func printBoard(tasks []obj) {
	if len(tasks) == 0 {
		fmt.Println("no open tasks.")
		return
	}
	one := textsafe.Oneline
	for _, t := range tasks {
		var b strings.Builder
		fmt.Fprintf(&b, "%-5s %s  [%s] %s", fmt.Sprintf("T%d", num(t, "id")), one(str(t, "title")), str(t, "to"), str(t, "state"))
		if given(t, "parent") {
			fmt.Fprintf(&b, " (under T%d)", num(t, "parent"))
		}
		if given(t, "edited_by") {
			b.WriteString("  edited by " + one(str(t, "edited_by")))
		}
		if given(t, "evidence") {
			b.WriteString("  DONE: " + one(str(t, "evidence")))
		}
		if gone, ok := t["discarded"].(obj); ok {
			fmt.Fprintf(&b, "  DISCARDED by %s: %s", one(str(gone, "by")), one(str(gone, "reason")))
		}
		fmt.Fprintf(&b, "  P%d  owner %s", num(t, "priority"), str(t, "asker")) // [the assignee] above; the owner may reopen it
		if tags := tagsOf(t); tags != "" {
			b.WriteString("  " + tags)
		}
		if given(t, "block_reason") {
			b.WriteString("  " + str(t, "block_reason"))
		}
		b.WriteString("  active " + stamp(t["last_activity"]))
		fmt.Println(b.String())
		if given(t, "mismatch") {
			fmt.Println("        ! " + str(t, "mismatch"))
		}
		if given(t, "hold_reason") {
			fmt.Println("        " + str(t, "hold_reason"))
		}
		for _, r := range list(t, "requests") {
			fmt.Printf("        request %s %s → %s %s %s\n", str(r, "name"), str(r, "from"), str(r, "to"), str(r, "state"), stamp(r["at"]))
		}
	}
}

func taskBoard(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, nil, []string{"--everyone"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	if !asking(c, "board") {
		return 1, true
	}
	board, err := c.Call("task.board", obj{"everyone": p.flags["--everyone"]})
	if err != nil {
		fmt.Printf("could not read the board: %v\n", err)
		return 1, true
	}
	rows := list(board, "mine")
	key := func(r obj) (int64, int64) { t, _ := r["task"].(obj); return num(t, "priority"), num(t, "id") }
	sort.SliceStable(rows, func(i, j int) bool {
		pi, ii := key(rows[i])
		pj, ij := key(rows[j])
		if pi != pj {
			return pi < pj
		}
		return ii < ij
	})
	if len(rows) == 0 {
		fmt.Println("no open tasks.")
		return 0, true
	}
	for _, r := range rows {
		t, _ := r["task"].(obj)
		now, _ := r["now"].(obj)
		parent := ""
		if given(t, "parent") {
			parent = fmt.Sprintf(" (under T%d)", num(t, "parent"))
		}
		fmt.Println(fit100(fmt.Sprintf("%-5s %s%s", fmt.Sprintf("T%d", num(t, "id")), textsafe.Oneline(str(t, "title")), parent)))
		said := nowSaid(now)
		fmt.Println(fit100(fmt.Sprintf("      assignee %s  owner %s  now: %s", str(t, "to"), str(t, "asker"), said)))
		if given(t, "hold_reason") {
			fmt.Println(fit100("      " + str(t, "hold_reason")))
		}
		if given(t, "mismatch") {
			fmt.Println(fit100("      ! " + str(t, "mismatch")))
		}
	}
	return 0, true
}

// nowSaid is who holds a task now, in words.
func nowSaid(now obj) string {
	var tasks []string
	for _, n := range anyList(now["tasks"]) {
		tasks = append(tasks, fmt.Sprintf("T%v", n))
	}
	var agents []string
	for _, a := range anyList(now["agents"]) {
		agents = append(agents, fmt.Sprint(a))
	}
	switch str(now, "kind") {
	case "waiting":
		return "waiting on " + strings.Join(tasks, ", ")
	case "held":
		return strings.Join(agents, ", ")
	case "sub_task":
		return "sub-task: " + strings.Join(agents, ", ")
	case "held_as_sub_task":
		var pairs []string
		for i := 0; i < len(tasks) && i < len(agents); i++ {
			pairs = append(pairs, fmt.Sprintf("%s (%s)", tasks[i], agents[i]))
		}
		return "held as sub-task " + strings.Join(pairs, ", ")
	case "result_in":
		return "you - a result is in"
	}
	return "nobody holds it"
}

func anyList(v any) []any {
	out, _ := v.([]any)
	for i, x := range out {
		if f, ok := x.(float64); ok && f == math.Trunc(f) {
			out[i] = int64(f)
		}
	}
	return out
}

// fit100 is one screen wide: plain text past 100 characters is cut with an ellipsis.
func fit100(line string) string {
	r := []rune(line)
	if len(r) <= 100 {
		return line
	}
	return string(r[:99]) + "…"
}

// planWords are TaskDetail.plan_state as hl task show writes it; none says nothing.
var planWords = map[string]string{"asked": "plan asked", "writing": "writing its plan", "written": "plan to read", "ok": "plan OK"}

// planLines are a task's plan block: the plan with its version and whether the founder marked it OK, or where the ask for one stands.
func planLines(t obj) []string {
	var out []string
	if p, ok := t["plan"].(obj); ok {
		head := fmt.Sprintf("plan (version %d, by %s %s", num(p, "version"), str(p, "by"), stamp(p["at"]))
		if mark, ok := p["ok"].(obj); ok {
			head += fmt.Sprintf("; OK by %s %s", str(mark, "by"), stamp(mark["at"]))
		}
		out = append(out, "", head+")", str(p, "text"))
	}
	if a, ok := t["plan_ask"].(obj); ok {
		line := fmt.Sprintf("plan asked of %s %s, waiting until it is done with what it was doing", str(a, "to"), stamp(a["at"]))
		if a["sent_at"] != nil {
			line = fmt.Sprintf("plan asked of %s, sent %s: being written", str(a, "to"), stamp(a["sent_at"]))
		}
		out = append(out, "", line)
	}
	if a, ok := t["core_ask"].(obj); ok {
		line := fmt.Sprintf("core logic asked of %s %s", str(a, "to"), stamp(a["at"]))
		if a["sent_at"] != nil {
			line += ", sent " + stamp(a["sent_at"])
		}
		if note := str(a, "note"); note != "" {
			line += ": " + note
		}
		out = append(out, "", line)
	}
	if r, ok := t["review"].(obj); ok {
		line := ""
		switch {
		case r["ready"] == true:
			line = fmt.Sprintf("Ready for the founder since %s (comment %d): Approve hands it to %s", stamp(r["at"]), num(r, "comment"), str(r, "land_by"))
		case r["ok"] == true && r["auto"] == true:
			line = "Approved without the founder (a fix to a screen): it goes to " + str(r, "land_by") + " to merge"
		case r["ok"] == true && num(r, "ok_from") > 0:
			line = fmt.Sprintf("Approved from the founder's comment %d: it goes to %s to merge", num(r, "ok_from"), str(r, "land_by"))
		case r["ok"] == true:
			line = "Approved by the founder: it goes to " + str(r, "land_by") + " to merge"
		}
		if n := num(r, "redo"); n > 0 {
			line = strings.TrimPrefix(fmt.Sprintf("%s; sent back %d×", line, n), "; ")
		}
		if line != "" {
			out = append(out, "")
			if s, ok := r["summary"].(obj); ok {
				out = append(out, str(s, "line"), "  Before: "+str(s, "before"), "  Now: "+str(s, "now"))
			}
			out = append(out, line)
		}
	}
	return out
}
