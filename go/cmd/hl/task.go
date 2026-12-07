package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// taskCmd is one `hl task` subcommand: it reads its parsed arguments; ok false refuses them with exit 2.
type taskCmd func(c *hlclient.Client, args []string) (int, bool)

var taskCmds = map[string]taskCmd{
	"new": taskNew, "begin": taskBegin, "handoff": taskHandoff, "start": taskStart, "note": taskNote,
	"comment": taskComment, "show": taskShow, "list": taskList, "queue": taskQueue(true), "draft": taskQueue(false),
	"edit": taskEdit, "merge": taskMerge, "done": taskDone, "reopen": taskReopen, "release": taskRelease,
	"discard": taskDiscard, "board": taskBoard, "wait": taskWait, "request": taskRequest,
	"turn": taskTurnGone, "pass": taskPop("pass"), "back": taskPop("send_back"), "plan": taskPlan,
	"ok": taskOK, "reason": taskReason,
}

// taskReads are the subcommands that change nothing, so no verb_chain is recorded for them.
var taskReads = []string{"list", "show", "board"}

func task(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	run := taskCmds[args[0]]
	if run == nil {
		return 0, false
	}
	return run(c, args[1:])
}

// mutating records the verb chain once the arguments parsed, for every write.
func mutating(c *hlclient.Client, sub string) {
	if !slices.Contains(taskReads, sub) {
		c.NoteVerbChain([]string{"task", sub})
	}
}

// asking is the asking agent, or false after printing why it cannot be named.
func asking(c *hlclient.Client, verb string) bool {
	if c.AskingAgent() == "" {
		fmt.Println(hlclient.WhoRefusal(verb))
		return false
	}
	return true
}

// said prints what a write said and answers its exit code.
func said(ok bool, text string) int {
	fmt.Println(text)
	if ok {
		return 0
	}
	return 1
}

// optOf is an optional option read by read: (value, given, ok); a value read refuses names what the option wants.
func optOf[T any](p parsed, name, wants string, read func(string) (T, bool)) (T, bool, bool) {
	v, given := p.opt(name)
	if !given {
		var zero T
		return zero, false, true
	}
	n, ok := read(v)
	if !ok {
		argProblem = fmt.Sprintf("%s %s, not %q", name, wants, v)
	}
	return n, true, ok
}

// optTask, optPriority and optTimeout are an optional option of that type.
func optTask(p parsed, name string) (int, bool, bool) {
	return optOf(p, name, "wants a task, T<n>", taskRef)
}
func optPriority(p parsed, name string) (int, bool, bool) {
	return optOf(p, name, "is 1 to 5", priority)
}
func optTimeout(p parsed, name string) (int64, bool, bool) {
	return optOf(p, name, "is a span like 30m or 2h", taskTimeout)
}

// optBlockers is every --blocked-by given, in order (the option repeats).
func optBlockers(p parsed) (all []int, ok bool) {
	for _, v := range p.each["--blocked-by"] {
		n, good := taskRef(v)
		if !good {
			argProblem = fmt.Sprintf("--blocked-by wants a task, T<n>, not %q", v)
			return nil, false
		}
		all = append(all, n)
	}
	return all, true
}

// blockedBy is the wire's blocked_by: the number alone for one blocker, the list for several.
func blockedBy(all []int) any {
	if len(all) == 1 {
		return all[0]
	}
	return all
}

// optEstimate is --estimate: story points (the daemon says which), or none to clear it (nil). ok false for anything else.
func optEstimate(p parsed) (points any, given, ok bool) {
	v, given := p.opt("--estimate")
	if !given {
		return nil, false, true
	}
	if v == "none" {
		return nil, true, true
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		argProblem = fmt.Sprintf("--estimate is a number of points or none, not %q", v)
	}
	return n, true, err == nil
}

// oneTask is a subcommand that takes T<n> and nothing else.
func oneTask(args []string) (int, bool) {
	p, ok := parse(args, nil, nil, nil)
	if !ok {
		return 0, false
	}
	if len(p.pos) != 1 {
		return wrongArgs("it takes one task, T<n>, and got %d word(s)", len(p.pos))
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		argProblem = fmt.Sprintf("%q is not a task: T<n>", p.pos[0])
	}
	return tid, ok
}

func taskNew(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--file", "--assign", "--owner", "--parent", "--request", "--blocked-by", "--priority", "--estimate", "--expects", "--timeout", "--tag", "--say", "--line", "--covers", "--summary"},
		[]string{"--duplicate-ok", "--no-parent", "--draft"}, map[string]string{"-t": "--timeout"})
	if !ok {
		return 0, false
	}
	if len(p.pos) < 1 || len(p.pos) > 2 {
		return wrongArgs("it takes the title and the body, each in quotes, and got %d word(s)", len(p.pos))
	}
	// --assign is who works the task; --owner is who answers for it, the opener when not given.
	assignee, hasAssign := p.opt("--assign")
	accountable, hasOwner := p.opt("--owner")
	parent, hasParent, ok1 := optTask(p, "--parent")
	serves, hasServes, ok6 := optTask(p, "--request")
	blockers, ok2 := optBlockers(p)
	prio, hasPrio, ok3 := optPriority(p, "--priority")
	timeout, hasTimeout, ok4 := optTimeout(p, "--timeout")
	points, hasEstimate, ok5 := optEstimate(p)
	lines, ok7 := newLineArgs(p)
	covers, hasCovers, ok8 := coversArg(p)
	if !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || !ok8 || (hasEstimate && points == nil) { // --expects is accepted and ignored
		return 0, false
	}
	mutating(c, "new")
	if !asking(c, "open a task") {
		return 1, true
	}
	file, _ := p.opt("--file")
	var body *string
	if len(p.pos) == 2 {
		body = &p.pos[1]
	}
	typed := func(title string) string {
		parts := []string{"hl task new", "--assign", assignee}
		if hasTimeout {
			t := fmt.Sprintf("%ds", timeout)
			if timeout%60 == 0 {
				t = fmt.Sprintf("%dm", timeout/60)
			}
			parts = append(parts, "-t", t)
		}
		parts = append(parts, shQuote(title))
		if hasOwner {
			parts = append(parts, "--owner", accountable)
		}
		if body != nil && *body != "-" {
			parts = append(parts, shQuote(*body))
		}
		if file != "" {
			parts = append(parts, "--file", shQuote(file))
		}
		if hasParent {
			parts = append(parts, fmt.Sprintf("--parent T%d", parent))
		}
		if hasServes {
			parts = append(parts, fmt.Sprintf("--request T%d", serves))
		}
		for _, b := range blockers {
			parts = append(parts, fmt.Sprintf("--blocked-by T%d", b))
		}
		if hasPrio {
			parts = append(parts, fmt.Sprintf("--priority P%d", prio))
		}
		if hasEstimate {
			parts = append(parts, fmt.Sprintf("--estimate %d", points))
		}
		for _, tag := range p.each["--tag"] {
			parts = append(parts, "--tag", shQuote(tag))
		}
		for _, line := range p.each["--line"] {
			parts = append(parts, "--line", shQuote(line))
		}
		if covers, given := p.opt("--covers"); given {
			parts = append(parts, "--covers", shQuote(covers))
		}
		if line, given := p.opt("--summary"); given {
			parts = append(parts, "--summary", shQuote(line))
		}
		return strings.Join(parts, " ")
	}
	if !hasAssign {
		if hasOwner { // --owner named who works a task until owner and assignee were split
			assignee, hasOwner = accountable, false
		} else {
			assignee = "<agent>"
		}
		fmt.Printf("a task needs --assign: who works it (--owner is who answers for it, you when not given). Try:\n  %s\n", typed(p.pos[0]))
		return 1, true
	}
	title := textsafe.Strip(textsafe.Oneline(p.pos[0]))
	if title == "" {
		fmt.Printf("a task needs a title. Try:\n  %s\n", typed("<title>"))
		return 1, true
	}
	inline := ""
	if body != nil {
		inline = *body
	}
	if file != "" || inline == "-" {
		text, why := textArg(body, file, "body")
		if why != "" {
			fmt.Println(why)
			return 1, true
		}
		inline = text
	}
	params := map[string]any{"owner": assignee, "title": title}
	if hasTimeout {
		params["time_box"] = fmt.Sprintf("%ds", timeout)
	}
	if b := textsafe.Strip(textsafe.Text(inline)); b != "" {
		params["body"] = b
	}
	if hasParent {
		params["parent"] = parent
	}
	if hasServes {
		params["request"] = serves
	}
	if p.flags["--duplicate-ok"] {
		params["duplicate_ok"] = true
	}
	if p.flags["--no-parent"] {
		params["no_parent"] = true
	}
	if p.flags["--draft"] {
		params["draft"] = true
	}
	if len(blockers) > 0 {
		params["blocked_by"] = blockedBy(blockers)
	}
	if hasPrio {
		params["priority"] = prio
	}
	if hasEstimate {
		params["estimate"] = points
	}
	if hasOwner {
		params["reporter"] = accountable
	}
	if tags := p.tags("--tag"); len(tags) > 0 {
		params["tags"] = tags
	}
	if len(lines) > 0 {
		params["lines"] = lines
	}
	if hasCovers {
		params["covers"] = covers
	}
	if line, given := p.opt("--summary"); given {
		params["summary"] = line
	}
	if say, given := p.opt("--say"); given {
		if wantsAnswer(say) {
			fmt.Println("refused: --say is news for the founder, read once and gone, and this reads as a question. To ask, put the founder on the task: " +
				"hl task comment T<n> add '<the question>' --turn human")
			return 1, true
		}
		params["say"] = say
	}
	done, msg, got := c.Written("task.new", params)
	fmt.Println(msg)
	if !done {
		return 1, true
	}
	fmt.Printf("T%v\n", got["task"]) // the number this opened, alone on the last line, for a script to read
	return 0, true
}

func taskBegin(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--chat", "--why", "--priority", "--expects"}, nil, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	chatText, hasChat := p.opt("--chat")
	why, hasWhy := p.opt("--why")
	chat, ok1 := requestArg(chatText)
	prio, hasPrio, ok2 := optPriority(p, "--priority")
	exp := "report"
	if v, given := p.opt("--expects"); given {
		if exp, ok = expects(v); !ok {
			return 0, false
		}
	}
	if !hasChat || !ok1 || !ok2 {
		return 0, false
	}
	mutating(c, "begin")
	if !asking(c, "begin a task") {
		return 1, true
	}
	title := textsafe.Strip(textsafe.Oneline(p.pos[0]))
	if title == "" {
		fmt.Println("a task needs a title")
		return 1, true
	}
	params := map[string]any{"title": title, "message": chat, "expects": exp}
	if hasWhy {
		params["why"] = why
	}
	if hasPrio {
		params["priority"] = prio
	}
	return said(c.Write("task.begin", params)), true
}

func taskHandoff(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--file", "--attach", "--checked", "--misses", "--tests", "--fresh-eyes", "--summary", "--before", "--now"}, nil, nil)
	if !ok || len(p.pos) < 2 || len(p.pos) > 3 {
		return 0, false
	}
	if t, given := p.opt("--tests"); given && t != "pass" && t != "fail" {
		return wrongArgs("--tests is pass or fail")
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return 0, false
	}
	mutating(c, "handoff")
	if !asking(c, "hand a task over") {
		return 1, true
	}
	var inline *string
	if len(p.pos) == 3 {
		inline = &p.pos[2]
	}
	file, _ := p.opt("--file")
	note := ""
	if inline == nil && file == "" { // a note is optional: none given is none sent
		if !hlclient.StdinIsTerminal() {
			note = readStdin()
		}
	} else if file == "-" || inline != nil && *inline == "-" { // an empty stdin is an empty note
		if file != "" && inline != nil {
			fmt.Println("give note inline or with --file, not both")
			return 1, true
		}
		note = readStdin()
	} else if text, why := textArg(inline, file, "note"); why != "" {
		fmt.Println(why)
		return 1, true
	} else {
		note = text
	}
	params := map[string]any{"task": tid, "to": p.pos[1], "note": note}
	if attach := p.each["--attach"]; len(attach) > 0 {
		params["files"] = absPaths(attach)
	}
	for _, k := range []string{"checked", "misses", "tests", "summary", "before", "now"} { // its own check, and what changes for the founder
		if v, given := p.opt("--" + k); given {
			params[k] = v
		}
	}
	if path, given := p.opt("--fresh-eyes"); given { // the fresh-eyes answer, kept verbatim from its file
		b, err := os.ReadFile(path)
		if err != nil {
			fmt.Printf("could not read %s: %v\n", path, err)
			return 1, true
		}
		params["fresh_eyes"] = string(b)
	}
	return said(c.Write("task.handoff", params)), true
}

// absPaths are the files as the daemon reads them, from its own cwd.
func absPaths(files []string) []string {
	out := make([]string, len(files))
	for i, f := range files {
		out[i], _ = filepath.Abs(f)
	}
	return out
}

func taskStart(c *hlclient.Client, args []string) (int, bool) {
	tid, ok := oneTask(args)
	if !ok {
		return 0, false
	}
	mutating(c, "start")
	if !asking(c, "start a task") {
		return 1, true
	}
	return said(c.Write("task.start", map[string]any{"task": tid})), true
}

func taskNote(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, nil, nil, nil)
	if !ok || len(p.pos) != 2 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return 0, false
	}
	mutating(c, "note")
	if !asking(c, "write a comment") {
		return 1, true
	}
	return said(c.Write("task.comment.add", map[string]any{"task": tid, "text": p.pos[1]})), true
}

func taskComment(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--file", "--attach", "--reply", "--revises", "--turn", "--done", "--later"}, []string{"--now"}, nil)
	if !ok || len(p.pos) < 2 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	verb, rest := p.pos[1], slices.Clone(p.pos[2:])
	now := p.flags["--now"]
	shape, known := map[string]int{"list": 0, "add": 1, "edit": 2, "delete": 1}[verb]
	if !ok || !known {
		return 0, false
	}
	var mid int
	if verb == "edit" || verb == "delete" { // an id that is not plain digits refuses the arguments
		if len(rest) > 0 {
			if mid, ok = integer(strings.TrimSpace(rest[0])); !ok {
				return 0, false
			}
		}
	}
	mutating(c, "comment")
	if !asking(c, "write a comment") {
		return 1, true
	}
	if now && verb != "add" {
		fmt.Println("--now goes with add")
		return 1, true
	}
	replyText, hasReply := p.opt("--reply")
	reply, okReply := integer(strings.TrimSpace(replyText))
	if hasReply && !okReply {
		fmt.Println("--reply wants the id of a comment")
		return 1, true
	}
	if hasReply && verb != "add" {
		fmt.Println("--reply goes with add")
		return 1, true
	}
	revisesText, hasRevises := p.opt("--revises")
	revises, okRevises := integer(strings.TrimSpace(revisesText))
	if hasRevises && (!okRevises || verb != "add") {
		fmt.Println("--revises goes with add, and wants the id of a comment of yours")
		return 1, true
	}
	attach := p.each["--attach"]
	if len(attach) > 0 && verb != "add" {
		fmt.Println("--attach goes with add")
		return 1, true
	}
	turn, hasTurn := p.opt("--turn")
	evidence, hasDone := p.opt("--done")
	if (hasTurn || hasDone) && verb != "add" {
		fmt.Println("--turn and --done go with add")
		return 1, true
	}
	if hasDone && (!hasTurn || strings.TrimSpace(turn) == "human") {
		fmt.Println("--done goes with --turn <agent>: a review whose pass closes the task")
		return 1, true
	}
	later, hasLater := p.opt("--later")
	if hasLater && (verb != "add" || hasTurn || hasDone) {
		fmt.Println("--later goes with add, and with no --turn or --done: it asks nothing until your done or handoff")
		return 1, true
	}
	file, _ := p.opt("--file")
	dash := len(rest) > 0 && rest[len(rest)-1] == "-"
	if (verb == "add" || verb == "edit") && (file != "" || dash) {
		var inline *string
		if dash {
			inline = &rest[len(rest)-1]
			rest = rest[:len(rest)-1]
		}
		text, why := textArg(inline, file, "comment text")
		if why != "" {
			fmt.Println(why)
			return 1, true
		}
		rest = append(rest, text)
	}
	if len(rest) != shape {
		fmt.Println(map[string]string{"list": "list takes nothing more", "add": "add takes the comment text",
			"edit": "edit takes the comment id, then the new text", "delete": "delete takes the comment id"}[verb])
		return 1, true
	}
	switch verb {
	case "list":
		return commentList(c, tid), true
	case "add":
		params := map[string]any{"task": tid, "text": rest[0]}
		if now {
			params["now"] = true
		}
		if hasReply {
			params["reply"] = reply
		}
		if hasRevises {
			params["revises"] = revises
		}
		if hasTurn {
			params["turn"] = turn
		}
		if hasDone {
			params["done"] = evidence
		}
		if hasLater {
			params["later"] = later
		}
		if len(attach) > 0 {
			params["files"] = absPaths(attach)
		}
		return said(c.Write("task.comment.add", params)), true
	}
	if verb == "edit" {
		return said(c.Write("task.comment.edit", map[string]any{"task": tid, "comment": mid, "text": rest[1]})), true
	}
	return said(c.Write("task.comment.delete", map[string]any{"task": tid, "comment": mid})), true
}

// taskPlan is hl task plan: the assignee keeps the task's plan from a file (--file PATH, - for stdin), or the founder marks it OK (--ok) or
// takes the OK back (--not-ok).
func taskPlan(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--file"}, []string{"--ok", "--not-ok"}, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return 0, false
	}
	file, hasFile := p.opt("--file")
	mark := p.flags["--ok"] || p.flags["--not-ok"]
	if hasFile == mark || p.flags["--ok"] && p.flags["--not-ok"] {
		fmt.Printf("give the plan with --file PATH, or mark it with --ok or --not-ok:\n  hl task plan T%d --file plan.md\n", tid)
		return 1, true
	}
	mutating(c, "plan")
	if mark {
		return said(c.Write("task.plan_ok", map[string]any{"task": tid, "ok": p.flags["--ok"]})), true
	}
	if !asking(c, "write a plan") {
		return 1, true
	}
	text, why := textArg(nil, file, "the plan")
	if why != "" {
		fmt.Println(why)
		return 1, true
	}
	return said(c.Write("task.plan", map[string]any{"task": tid, "text": text})), true
}

func taskQueue(queued bool) taskCmd {
	sub, method, verb := "draft", "task.draft", "draft a task"
	if queued {
		sub, method, verb = "queue", "task.queue", "queue a task"
	}
	return func(c *hlclient.Client, args []string) (int, bool) {
		p, ok := parse(args, nil, nil, nil)
		if !ok || len(p.pos) == 0 {
			return 0, false
		}
		tids, ok := taskRefs(p.pos)
		if !ok {
			return 0, false
		}
		mutating(c, sub)
		if !asking(c, verb) {
			return 1, true
		}
		failed := false
		for _, tid := range tids { // one call each: a refusal of one does not hold back the rest
			done, msg := c.Write(method, map[string]any{"tasks": []int{tid}})
			fmt.Println(msg)
			failed = failed || !done
		}
		if failed {
			return 1, true
		}
		return 0, true
	}
}

func taskEdit(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--assign", "--owner", "--title", "--body", "--body-file", "--priority", "--estimate", "--blocked-by", "--unblock",
		"--timeout", "--tag", "--untag", "--pr", "--repo", "--parent", "--request", "--line", "--covers", "--summary"}, []string{"--no-parent"}, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	prio, hasPrio, ok1 := optPriority(p, "--priority")
	blockers, ok2 := optBlockers(p)
	unblock, hasUnblock, ok3 := optTask(p, "--unblock")
	timeout, hasTimeout, ok4 := optTimeout(p, "--timeout")
	prText, hasPR := p.opt("--pr")
	pr, err := strconv.ParseInt(strings.TrimPrefix(prText, "#"), 10, 64)
	prRepo, hasRepo := p.opt("--repo")
	points, hasEstimate, ok5 := optEstimate(p)
	parent, hasParent, ok6 := optTask(p, "--parent")
	reqText, hasRequest := p.opt("--request")
	serves, ok7 := 0, true
	if hasRequest && reqText != "none" {
		serves, ok7 = taskRef(reqText)
	}
	lines, ok8 := lineArgs(p)
	covers, hasCovers, ok9 := coversArg(p)
	if !ok || !ok1 || !ok2 || !ok3 || !ok4 || !ok5 || !ok6 || !ok7 || !ok8 || !ok9 || hasPR && (err != nil || pr <= 0) || hasRepo && !hasPR || hasParent && p.flags["--no-parent"] {
		return 0, false
	}
	mutating(c, "edit")
	if !asking(c, "edit a task") {
		return 1, true
	}
	// --owner moved the work until owner and assignee were split; alone it would now quietly leave the work where it is.
	if owner, given := p.opt("--owner"); given {
		if _, assigned := p.opt("--assign"); !assigned {
			fmt.Printf("--owner is who answers for a task, not who works it, so it needs --assign too. To move the work:\n  hl task edit T%d --assign %s\n"+
				"To change only who answers for it, name the assignee it keeps:\n  hl task edit T%d --owner %s --assign <its assignee>\n", tid, owner, tid, owner)
			return 1, true
		}
	}
	params := map[string]any{"task": tid}
	body, hasBody := p.opt("--body")
	bodyFile, _ := p.opt("--body-file")
	if hasBody || bodyFile != "" {
		var inline *string
		if hasBody {
			inline = &body
		}
		text, why := textArg(inline, bodyFile, "body")
		if why != "" {
			fmt.Println(why)
			return 1, true
		}
		params["body"] = text
	}
	if v, given := p.opt("--assign"); given { // the wire's owner is who works the task, its reporter who answers for it
		params["owner"] = v
	}
	if v, given := p.opt("--owner"); given {
		params["reporter"] = v
	}
	if v, given := p.opt("--title"); given {
		params["title"] = v
	}
	if v, given := p.opt("--summary"); given {
		params["summary"] = v
	}
	if hasPrio {
		params["priority"] = prio
	}
	if hasEstimate {
		params["estimate"] = points
	}
	if hasTimeout {
		params["time_box"] = fmt.Sprintf("%ds", timeout)
	}
	if len(blockers) > 0 {
		params["blocked_by"] = blockedBy(blockers)
	}
	if hasPR {
		params["pr"] = pr
		// A bare number is of the checkout this runs in, as hl task wait --pr reads it: said here, where the origin is known.
		if !hasRepo {
			prRepo = originRepo()
		}
		if prRepo != "" {
			params["pr_repo"] = prRepo
		}
	}
	if hasUnblock {
		params["unblock"] = unblock
	}
	if hasParent {
		params["parent"] = parent
	}
	if p.flags["--no-parent"] {
		params["no_parent"] = true
	}
	if hasRequest && serves == 0 {
		params["no_request"] = true
	} else if hasRequest {
		params["request"] = serves
	}
	if tags := p.tags("--tag"); len(tags) > 0 {
		params["add_tags"] = tags
	}
	if tags := p.tags("--untag"); len(tags) > 0 {
		params["remove_tags"] = tags
	}
	if len(lines) > 0 {
		params["lines"] = lines
	}
	if hasCovers {
		params["covers"] = covers
	}
	if len(params) == 1 {
		fmt.Println("edit needs a new assignee, a new owner, a new title, --body, --priority, --estimate, --blocked-by, --unblock, --timeout, --tag, --untag, --pr, --parent, --no-parent, --request, --line, --covers or --summary")
		return 1, true
	}
	return said(c.Write("task.edit", params)), true
}

func taskMerge(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, nil, nil, nil)
	if !ok || len(p.pos) < 2 {
		return 0, false
	}
	tids, ok := taskRefs(p.pos)
	if !ok {
		return 0, false
	}
	mutating(c, "merge")
	if !asking(c, "merge tasks") {
		return 1, true
	}
	return said(c.Write("task.merge", map[string]any{"into": tids[0], "tasks": tids[1:]})), true
}

func taskDone(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--request", "--repo", "--commit", "--shot"}, []string{"--reason"}, nil)
	if !ok || len(p.pos) < 1 || len(p.pos) > 2 {
		return 0, false
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return 0, false
	}
	req, hasReq := p.opt("--request")
	request, ok := requestArg(req)
	if hasReq && !ok {
		return 0, false
	}
	mutating(c, "done")
	if !asking(c, "mark a task done") {
		return 1, true
	}
	// A sha is checked against the repo this is typed in unless --repo names another.
	repo, _ := p.opt("--repo")
	if repo != "" {
		repo = cleanPath(repo)
	} else {
		wd, err := unix.Getwd()
		if err != nil {
			fmt.Printf("error: %v\n", err)
			return 1, true
		}
		repo = wd
	}
	params := map[string]any{"task": tid, "repo": repo}
	if len(p.pos) == 2 {
		evidence := p.pos[1]
		if evidence == "-" {
			var why string
			if evidence, why = textArg(&evidence, "", "evidence"); why != "" {
				fmt.Println(why)
				return 1, true
			}
		}
		params["evidence"] = strings.TrimSpace(evidence) // a heredoc's last newline would keep a sha from reading as one
		if p.flags["--reason"] {
			params["reason"] = true
		}
	}
	if hasReq {
		params["request"] = request
	}
	if v, given := p.opt("--commit"); given {
		params["commit"] = v
	}
	if shots := p.each["--shot"]; len(shots) > 0 {
		wd, err := unix.Getwd()
		if err != nil {
			fmt.Printf("error: %v\n", err)
			return 1, true
		}
		abs := make([]string, len(shots)) // the daemon would read a relative path from its own cwd
		for i, s := range shots {
			if !filepath.IsAbs(s) {
				s = filepath.Join(wd, s)
			}
			abs[i] = filepath.Clean(s)
		}
		params["shots"] = abs
	}
	return said(c.Write("task.done", params)), true
}

func taskReopen(c *hlclient.Client, args []string) (int, bool) {
	return taskWithReason(c, args, "reopen", "reopen a task", "task.reopen", "note", true)
}

// taskDiscard is `hl task discard T<n> "<why>"`, or a batch: `hl task discard T1 T2 --why "<why>" [--why-each T2="<why>"]...`, one call
// that discards all of them or none.
func taskDiscard(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--why-each"}, nil, nil)
	if !ok {
		return 0, false
	}
	if p.opts["--why"] == "" && len(p.each["--why-each"]) == 0 {
		return taskWithReason(c, args, "discard", "discard a task", "task.discard", "reason", false)
	}
	tids, ok := taskRefs(p.pos)
	if !ok || len(tids) == 0 {
		return 0, false
	}
	reasons := map[string]any{}
	for _, e := range p.each["--why-each"] {
		ref, why, cut := strings.Cut(e, "=")
		tid, isTask := taskRef(ref)
		if !cut || !isTask || strings.TrimSpace(why) == "" {
			return 0, false
		}
		reasons[strconv.Itoa(tid)] = why
	}
	mutating(c, "discard")
	if !asking(c, "discard tasks") {
		return 1, true
	}
	list := make([]any, len(tids))
	for i, t := range tids {
		list[i] = t
	}
	return said(c.Write("task.discard", map[string]any{"tasks": list, "reason": p.opts["--why"], "reasons": reasons})), true
}

// taskWithReason is a subcommand taking T<n> and a reason, sent as key; with optional the reason may be left out.
func taskWithReason(c *hlclient.Client, args []string, sub, verb, method, key string, optional bool) (int, bool) {
	p, ok := parse(args, nil, nil, nil)
	if !ok {
		return 0, false
	}
	if len(p.pos) > 2 || len(p.pos) < 2 && !(optional && len(p.pos) == 1) {
		return wrongArgs("it takes T<n> and the %s in quotes, and got %d word(s)", key, len(p.pos))
	}
	tid, ok := taskRef(p.pos[0])
	if !ok {
		return wrongArgs("%q is not a task: T<n>", p.pos[0])
	}
	mutating(c, sub)
	if !asking(c, verb) {
		return 1, true
	}
	params := map[string]any{"task": tid}
	if len(p.pos) == 2 {
		params[key] = p.pos[1]
	}
	return said(c.Write(method, params)), true
}

// taskReason is `hl task reason T<n> "<line>"`: why the task costs far above its usual, kept beside its spend.
func taskReason(c *hlclient.Client, args []string) (int, bool) {
	return taskWithReason(c, args, "reason", "say why a task costs what it does", "task.reason", "reason", false)
}

func taskRelease(c *hlclient.Client, args []string) (int, bool) {
	return taskWithReason(c, args, "release", "release a task", "task.release", "reason", true)
}

// taskRequest is `hl task request <msg> ["<title>"]`: a founder's message made a request, a task the founder opened.
func taskRequest(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--owner"}, nil, nil)
	if !ok {
		return 0, false
	}
	if len(p.pos) < 1 || len(p.pos) > 2 {
		return wrongArgs("it takes the founder's message and, in quotes, a title, and got %d word(s)", len(p.pos))
	}
	msg, ok := requestArg(p.pos[0])
	if !ok {
		return wrongArgs("%q is not a message: msg_<hash>", p.pos[0])
	}
	mutating(c, "request")
	if !asking(c, "make a request") {
		return 1, true
	}
	params := map[string]any{"request": msg}
	if len(p.pos) == 2 {
		params["title"] = p.pos[1]
	}
	if owner, given := p.opt("--owner"); given {
		params["owner"] = owner
	}
	return said(c.Write("task.request", params)), true
}
