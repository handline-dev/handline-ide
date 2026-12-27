package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// propose raises a roster change for the founder to decide, lists proposals, or takes one back. The founder decides in the app.
func propose(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	switch sub, rest := args[0], args[1:]; sub {
	case "add", "retire", "rename", "workspace", "context":
		return proposalPropose(c, sub, rest)
	case "settings":
		return proposalSettings(c, rest)
	case "rules":
		return proposalRules(c, rest)
	case "sandbox":
		return proposalSandbox(c, rest)
	case "secret":
		return proposalSecret(c, rest)
	case "schedule":
		return proposalSchedule(c, rest)
	case "bundle":
		return proposalBundle(c, rest)
	case "run":
		return proposalRun(c, rest)
	case "move":
		code, ok, _ := askCall(c, "agent", append([]string{"move"}, rest...))
		return code, ok
	case "withdraw":
		p, ok := parse(rest, nil, nil, nil)
		if !ok || len(p.pos) != 1 {
			return 0, false
		}
		if c.AskingAgent() == "" {
			fmt.Println(hlclient.WhoRefusal("withdraw"))
			return 1, true
		}
		n, err := strconv.ParseInt(p.pos[0], 16, 64)
		if err != nil {
			fmt.Printf("no proposal %s\n", p.pos[0])
			return 1, true
		}
		return said(c.Write("proposal.withdraw", map[string]any{"proposal": n})), true
	case "list":
		return proposalList(c, rest)
	}
	return 0, false
}

func proposalPropose(c *hlclient.Client, kind string, args []string) (int, bool) {
	valued := []string{"--why"}
	switch kind {
	case "add":
		valued = append(valued, "--group", "--repo", "--model", "--effort", "--vendor")
	case "context":
		valued = append(valued, "--role-file", "--base-file", "--rules-file")
	case "rename":
		valued = append(valued, "--to")
	case "workspace":
		valued = append(valued, "--member", "--repo", "--model", "--effort", "--vendor")
	}
	p, ok := parse(args, valued, nil, nil)
	want := 1
	if !ok {
		return 0, false
	}
	if len(p.pos) != want {
		return wrongArgs("it takes %s, and got %d word(s)", map[int]string{1: "one agent", 2: "two agents"}[want], len(p.pos))
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	if _, ok := p.opt("--to"); kind == "rename" && !ok {
		return wrongArgs("--to is missing: the new name")
	}
	if len(p.each["--member"]) == 0 && kind == "workspace" {
		return wrongArgs("--member is missing: at least one")
	}
	me := c.AskingAgent()
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	c.NoteVerbChain([]string{"propose", kind})
	if kind == "workspace" {
		if got, err := c.Call("workspaces.list", nil); err == nil {
			for _, w := range list(got, "workspaces") {
				if str(w, "name") == p.pos[0] || str(w, "key") == p.pos[0] {
					fmt.Printf("workspace %s exists: to give it a folder, `hl workspace add-folder %s <path>`; to add an agent, `hl propose add %s/<name> --why \"<why>\"`\n", p.pos[0], p.pos[0], p.pos[0])
					return 1, true
				}
			}
		}
	}
	hargs := map[string]any{"name": p.pos[0]}
	params := map[string]any{"kind": wireKind(kind), "why": why, "args": hargs}
	if want == 2 {
		hargs["to"] = p.pos[1]
	}
	for _, o := range []string{"group", "repo", "model", "effort", "vendor", "to"} {
		if v, ok := p.opt("--" + o); ok {
			hargs[o] = v
		}
	}
	if kind == "workspace" {
		var members []string
		repos := map[string]any{}
		for _, m := range p.each["--member"] {
			n, r, hasRepo := strings.Cut(m, "=")
			members = append(members, n)
			if hasRepo && r != "" {
				if !strings.HasPrefix(n, p.pos[0]+"/") {
					n = p.pos[0] + "/" + n
				}
				repos[n] = r
			}
		}
		if r, ok := p.opt("--repo"); ok {
			repos[p.pos[0]] = r
		}
		hargs["members"], hargs["repos"] = members, repos
	}
	if kind == "context" {
		sets := map[string]any{}
		for _, f := range [][2]string{{"role", "--role-file"}, {"base", "--base-file"}, {"rules", "--rules-file"}} {
			if path, ok := p.opt(f[1]); ok && path != "" {
				path = expandHome(path)
				b, err := os.ReadFile(path)
				if err != nil {
					fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
					return 1, true
				}
				sets[f[0]] = string(b)
			}
		}
		hargs["sets"] = sets
	}
	return said(c.Write("proposal.propose", params)), true
}

// The kind proposal.propose knows a new workspace by, and the word hl has for it: in hl a group is a set of agents inside a workspace.
const workspaceKind, workspaceWord = "team", "workspace"

func wireKind(word string) string {
	if word == workspaceWord {
		return workspaceKind
	}
	return word
}

func kindWord(kind string) string {
	if kind == workspaceKind {
		return workspaceWord
	}
	return kind
}

// proposalSettings asks the founder for settings at one scope: `hl propose settings [<agent>] <key>=<value> ... [--agent|--workspace|
// --device|--account <name>] --why "..."` (no scope: the cluster), applied through setting.set once the founder OKs it. It is how an agent
// asks for a change it may not make itself; which keys there are and what values they take the daemon says.
func proposalSettings(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, append([]string{"--why", "--reset", "--comment"}, scopeOpts...), nil, nil)
	resets := p.tags("--reset")
	if !ok || len(p.pos)+len(resets) < 1 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	hargs := map[string]any{}
	for _, o := range scopeOpts {
		if v, given := p.opt(o); given {
			hargs[strings.TrimPrefix(o, "--")] = v
		}
	}
	words := p.pos
	if len(words) > 0 && !strings.Contains(words[0], "=") { // the agent, named first
		if len(hargs) > 0 {
			return wrongArgs("name the agent first or one scope option, not both")
		}
		hargs["agent"], words = words[0], words[1:]
	}
	if len(words)+len(resets) == 0 {
		return 0, false
	}
	sets, problem := keyValues(words)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	hargs["sets"] = sets
	if len(resets) > 0 {
		hargs["resets"] = resets
	}
	if problem := commentArg(p, hargs); problem != "" {
		return wrongArgs("%s", problem)
	}
	if c.AskingAgent() == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	c.NoteVerbChain([]string{"propose", "settings"})
	return said(c.Write("proposal.propose", map[string]any{"kind": "settings", "why": why, "args": hargs})), true
}

// commentArg puts --comment, the owner's comment on a task the asking agent holds that orders the change, in hargs: the daemon applies
// the ask at once as approved by it when it changes only what a comment may approve, and raises any other for the owner. It says what is
// wrong with it, or "".
func commentArg(p parsed, hargs map[string]any) string {
	v, given := p.opt("--comment")
	if !given {
		return ""
	}
	n, ok := integer(v)
	if !ok {
		return "--comment is the owner's comment number"
	}
	hargs["comment"] = n
	return ""
}

// keyValues reads words written key=value, or says which is not.
func keyValues(words []string) (map[string]any, string) {
	out := map[string]any{}
	for _, kv := range words {
		k, v, has := strings.Cut(kv, "=")
		if !has || k == "" {
			return nil, fmt.Sprintf("%q is not key=value", kv)
		}
		if _, twice := out[k]; twice {
			return nil, k + " is given twice"
		}
		out[k] = v
	}
	return out, ""
}

// proposalRules asks the founder for kept rules of a workspace, or of the machine default: `hl propose rules <workspace|machine>
// <key>=<value> ... --why "..."`, set by the founder's OK; an empty value clears a rule. Which keys and values there are the daemon says.
func proposalRules(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--comment"}, nil, nil)
	if !ok || len(p.pos) < 2 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	sets, problem := keyValues(p.pos[1:])
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	hargs := map[string]any{"name": p.pos[0], "sets": sets}
	if problem := commentArg(p, hargs); problem != "" {
		return wrongArgs("%s", problem)
	}
	if c.AskingAgent() == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	c.NoteVerbChain([]string{"propose", "rules"})
	return said(c.Write("proposal.propose", map[string]any{"kind": "rules", "why": why, "args": hargs})), true
}

// proposalSandbox asks the founder for one entry of the asking agent's sandbox list: `hl propose sandbox <host|command|write|cert> [<value>]
// --why "..."`. The founder's OK adds it and keeps the rest.
func proposalSandbox(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--comment"}, nil, nil)
	if !ok || len(p.pos) < 1 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	kind, value := p.pos[0], strings.Join(p.pos[1:], " ")
	hargs := map[string]any{"sets": map[string]any{"kind": kind, "value": value}}
	if problem := commentArg(p, hargs); problem != "" {
		return wrongArgs("%s", problem)
	}
	me := c.AskingAgent()
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	hargs["name"] = me
	c.NoteVerbChain([]string{"propose", "sandbox"})
	return said(c.Write("proposal.propose", map[string]any{"kind": "sandbox", "why": why, "args": hargs})), true
}

// proposalSecret asks the founder to change the asking agent's secrets: `hl propose secret [NAME]... [--file NAME]... [--runs-only]
// [--remove NAME]... [--to-runs NAME]... [--to-env NAME]... [--workspace] --why "..."`. The founder types the added values in on the
// card; the agent is told only what was done to which names.
func proposalSecret(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--file", "--remove", "--to-runs", "--to-env"}, []string{"--runs-only", "--workspace"}, nil)
	files, remove, toRuns, toEnv := p.tags("--file"), p.tags("--remove"), p.tags("--to-runs"), p.tags("--to-env")
	if !ok || len(p.pos)+len(files)+len(remove)+len(toRuns)+len(toEnv) == 0 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	me := c.AskingAgent()
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	ask := map[string]any{"name": me, "secrets": p.pos, "runs_only": p.flags["--runs-only"], "scope": "agent"}
	for k, names := range map[string][]any{"files": files, "remove": remove, "to_runs": toRuns, "to_env": toEnv} {
		if len(names) > 0 {
			ask[k] = names
		}
	}
	if p.flags["--workspace"] {
		ask["scope"] = "workspace"
	}
	c.NoteVerbChain([]string{"propose", "secret"})
	return said(c.Write("proposal.propose", map[string]any{"kind": "secret", "why": why, "args": ask})), true
}

// proposalSchedule raises a recurring message for an agent for the founder to decide: a new schedule, an edit of one (--was names it) or its removal.
func proposalSchedule(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--cron", "--message", "--was", "--was-message"}, []string{"--remove"}, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	cron, _ := p.opt("--cron")
	message, _ := p.opt("--message")
	was, edits := p.opt("--was")
	wasMessage, _ := p.opt("--was-message")
	action := "add"
	switch {
	case p.flags["--remove"]:
		action = "remove"
		if cron != "" || message != "" || !edits {
			return wrongArgs("--remove takes only --was (the cron of the schedule to stop), and --was-message if two share it")
		}
	case edits:
		action = "edit"
		if cron == "" && message == "" {
			return wrongArgs("--was edits a schedule: give the new --cron, the new --message, or both")
		}
	case cron == "" || message == "":
		return wrongArgs("a new schedule needs --cron and --message")
	}
	if wasMessage != "" && !edits {
		return wrongArgs("--was-message goes with --was")
	}
	me := c.AskingAgent()
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	c.NoteVerbChain([]string{"propose", "schedule"})
	hargs := map[string]any{"name": p.pos[0], "action": action}
	for k, v := range map[string]string{"cron": cron, "message": message, "was_cron": was, "was_message": wasMessage} {
		if v != "" {
			hargs[k] = v
		}
	}
	return said(c.Write("proposal.propose", map[string]any{"kind": "schedule", "why": why, "args": hargs})), true
}

// proposalBundle raises several changes as one proposal, decided once: --file is a JSON list of changes, each {"kind", "name", ...}, its kind
// the word after hl propose, an add's with its "job". --template names the team template it follows, each --saw a line of what the lead saw.
func proposalBundle(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--file", "--template", "--saw"}, nil, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	path, ok := p.opt("--file")
	if !ok {
		return wrongArgs("--file is missing: a JSON list of changes")
	}
	b, err := os.ReadFile(expandHome(path))
	if err != nil {
		fmt.Fprintf(os.Stderr, "%s: %v\n", path, err)
		return 1, true
	}
	var changes []any
	if err := json.Unmarshal(b, &changes); err != nil {
		fmt.Fprintf(os.Stderr, "%s is not a JSON list of changes: %v\n", path, err)
		return 1, true
	}
	for i, ch := range changes {
		m, _ := ch.(map[string]any)
		switch kind := str(m, "kind"); kind {
		case workspaceKind:
			return wrongArgs("change %d: no kind %q: a new workspace is %q", i+1, kind, workspaceWord)
		case workspaceWord:
			m["kind"] = workspaceKind
		}
	}
	if c.AskingAgent() == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	c.NoteVerbChain([]string{"propose", "bundle"})
	bargs := map[string]any{"name": fmt.Sprintf("%d changes", len(changes)), "changes": changes}
	if name, ok := p.opt("--template"); ok {
		bargs["template"] = name
	}
	if saw := p.each["--saw"]; len(saw) > 0 {
		bargs["saw"] = saw
	}
	return said(c.Write("proposal.propose", map[string]any{"kind": "bundle", "why": why, "args": bargs})), true
}

// proposalRun asks the founder to run a shell command for the asking agent: their approve runs it in a terminal window in --cwd (default
// the current folder), and the agent is told how it ended, with its last rows. Each --secret names a secret the owner keeps for runs
// only, which the command gets in its environment and no session ever does.
func proposalRun(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--why", "--cwd", "--secret"}, nil, nil)
	if !ok || len(p.pos) != 1 {
		return 0, false
	}
	why, problem := proposalWhy(p)
	if problem != "" {
		return wrongArgs("%s", problem)
	}
	cwd, _ := p.opt("--cwd")
	cwd, err := filepath.Abs(expandHome(cwd)) // as the folder hl is typed in reads it; none is that folder
	if err != nil {
		return wrongArgs("--cwd %s cannot be read: %v", cwd, err)
	}
	me := c.AskingAgent()
	if me == "" {
		fmt.Println(hlclient.WhoRefusal("propos"))
		return 1, true
	}
	run := map[string]any{"name": me, "command": p.pos[0], "cwd": cwd}
	if names := p.tags("--secret"); len(names) > 0 {
		run["secrets"] = names
	}
	c.NoteVerbChain([]string{"propose", "run"})
	return said(c.Write("proposal.propose", map[string]any{"kind": "run", "why": why, "args": run})), true
}

// proposalWhy is --why, or what is wrong with it: missing, or naming a message the founder cannot read.
func proposalWhy(p parsed) (why, problem string) {
	why, ok := p.opt("--why")
	if !ok {
		return "", "--why is missing: say why, for the founder to decide"
	}
	if ref := messageRef.FindString(why); ref != "" {
		return "", "--why names " + ref + ": say the reason in words, a message number means nothing to the founder"
	}
	return why, ""
}

// messageRef is a message number in a reason (the app's MESSAGE_REF).
var messageRef = regexp.MustCompile(`\b(?:msg_[0-9a-f]{7}|handline-msg [0-9a-f]{8,})\b`)

// expandHome is a path with a leading ~/ taken to the home folder.
func expandHome(path string) string {
	if strings.HasPrefix(path, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}

func proposalList(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, nil, []string{"--json", "--all"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	got, err := c.Call("proposal.list", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the proposals cannot be read: %v\n", err)
		return 1, true
	}
	props := list(got, "proposals")
	if p.flags["--json"] {
		if !p.flags["--all"] {
			props = slices.DeleteFunc(props, func(r map[string]any) bool { return str(r, "state") != "open" })
		}
		out, _ := json.MarshalIndent(props, "", "  ")
		fmt.Println(string(out))
		return 0, true
	}
	if len(props) == 0 {
		fmt.Println("no proposals")
		return 0, true
	}
	var names, kinds []string
	for _, r := range props {
		names = append(names, textsafe.Oneline(str(r, "agent")))
		kinds = append(kinds, kindWord(str(r, "kind")))
	}
	w, kw := nameCol(names), nameCol(kinds)
	for _, r := range props {
		by := str(r, "requested_by")
		if by == "" {
			by = "?"
		}
		fmt.Printf("%08x  %s%s%sby %s\n", num(r, "id"), pad(kindWord(str(r, "kind")), kw), pad(textsafe.Oneline(str(r, "agent")), w), pad(str(r, "state"), 13), textsafe.Oneline(by))
		if run, ok := r["run"].(map[string]any); ok {
			fmt.Printf("          %s\n", runLine(run))
		}
		if k := str(r, "kind"); k == "settings" || k == "rules" {
			for _, l := range strings.Split(str(r, "diff"), "\n") {
				fmt.Printf("          %s\n", textsafe.Oneline(l))
			}
		}
	}
	return 0, true
}

// runLine is a run proposal's command and how its run stands: not started, running, or ended with its exit.
func runLine(run map[string]any) string {
	state := str(run, "state")
	switch state {
	case "":
		state = "not started"
	case "done", "failed":
		state += fmt.Sprintf(" (exit %d)", num(run, "exit"))
	}
	line := fmt.Sprintf("%s in %s: %s", state, textsafe.Oneline(str(run, "cwd")), textsafe.Oneline(str(run, "command")))
	if risks, _ := run["risks"].([]any); len(risks) > 0 {
		marks := make([]string, len(risks))
		for i, m := range risks {
			marks[i] = fmt.Sprint(m)
		}
		line += "  [" + strings.Join(marks, ", ") + "]"
	}
	return line
}
