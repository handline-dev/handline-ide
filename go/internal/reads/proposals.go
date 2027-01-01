package reads

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

const (
	settledWindow = policy.ProposalSettledShown
	settledMax    = 50
	maxError      = 400
)

var proposalKinds = map[string]bool{"add": true, "retire": true, "rename": true,
	"team": true, "settings": true, "context": true, "schedule": true, "bundle": true, "run": true, "sandbox": true, "rules": true, "secret": true, "hang": true, "call": true,
	rulesfold.ReviewKind: true}

// proposalState is the wire word for a proposal file's state: "proposed" waits for the founder, and so does "approved", an approval whose
// apply never began or is being applied (the daemon goes on with it); "applying" waits for running turns to end, "applied" is done. "enacting" and "failed" are a human's own change,
// and are not served.
var proposalState = map[string]string{"proposed": "open", "approved": "open", "in_progress": "open", "interrupted": "open", "applying": "applying", "applied": "approved",
	"rejected": "rejected", "withdrawn": "withdrawn"}

func sha256Hex(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func sortedASCIIJSON(v map[string]any) string { return jsontext.Spaced(v, true, true) }

type proposal struct {
	flat
	wireID  int64
	state   string
	created int64
	settled int64
}

func (p proposal) waits() bool {
	return p.state == "open" || p.state == "applying"
}

// running is an approved run proposal whose command still runs: the founder who started it keeps it in Your turn, with its Stop, until
// it ends.
func (e *Env) running(p proposal) bool {
	if p.state != "approved" || p.text("kind") != "run" {
		return false
	}
	r, ok, err := cmdruns.OfProposalRun(e.DB, p.wireID)
	return err == nil && ok && r.State == "running"
}

// readProposals parses the proposal files. A file that cannot be read leaves the snapshot incomplete and eligible for retry.
func (e *Env) readProposals() ([]proposal, bool) {
	files, _ := filepath.Glob(filepath.Join(e.Home, "proposals", "*.yaml"))
	sort.Strings(files)
	var out []proposal
	complete := true
	for _, file := range files {
		raw, err := os.ReadFile(file)
		if err != nil {
			complete = false
			continue
		}
		f, err := parseFlat(string(raw))
		if err != nil || !f.truthy("id") || !proposalKinds[f.text("kind")] || !f.truthy("agent") {
			continue
		}
		id, ok := f.get("id").(string)
		if !ok || id == "" || strings.Trim(id, "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ") != "" {
			continue
		}
		n, err := strconv.ParseInt(id, 16, 64)
		state, known := proposalState[f.text("state")]
		if err != nil || !known {
			continue
		}
		p := proposal{flat: f, wireID: n, state: state}
		p.created, _ = f.get("created").(int64)
		p.settled = p.created
		for _, k := range []string{"decided", "applied"} { // applied wins, as card()'s `at` has it
			if t, _ := f.get(k).(int64); t != 0 {
				p.settled = t
			}
		}
		out = append(out, p)
	}
	return out, complete
}

// shownAgent is Proposal.agent: the agent's name, or a bundle's count of changes.
func (p proposal) shownAgent() string {
	if p.text("kind") == "bundle" {
		return fmt.Sprintf("%d changes", len(p.items()))
	}
	return p.text("agent")
}

// proposalDetails controls whether a view includes changes and checks the worktrees an open retire step would meet.
type proposalDetails int

const (
	summaryOnly proposalDetails = iota
	withoutDryRun
	withDryRun
)

func (e *Env) proposalView(p proposal) map[string]any { return e.proposalViewOf(p, withDryRun) }

func (e *Env) proposalViewOf(p proposal, details proposalDetails) map[string]any {
	v := map[string]any{"id": p.wireID, "kind": p.text("kind"), "agent": p.shownAgent(), "title": e.titleOf(p), "diff": p.diff(),
		"subject": p.subject(), "state": p.state, "created": ts(p.created), "settled": nil, "error": nil}
	switch p.state {
	case "open":
	case "applying":
		var waiting []any
		for _, a := range strings.Split(p.text("waiting_on"), ",") {
			if a != "" {
				waiting = append(waiting, a)
			}
		}
		v["waiting_on"] = waiting
		if t, _ := p.get("waiting_since").(int64); t != 0 {
			v["waiting_since"] = ts(t)
		}
	default:
		v["settled"] = ts(p.settled)
	}
	if p.state == "approved" && p.truthy("start_agent") {
		state := "waiting"
		if p.text("start_state") == "failed" {
			state = "failed"
		}
		v["follow_up"] = map[string]any{"agent": p.text("start_agent"), "state": state, "text": textsafe.Cut(p.text("start_why"), maxError)}
	}
	if p.state == "open" && p.truthy("error") {
		v["error"] = textsafe.Cut(p.text("error"), maxError)
	}
	if p.truthy("requested_by") {
		v["requested_by"] = p.text("requested_by")
	}
	reasonAndMove(p, v)
	if p.truthy("note") {
		v["note"] = p.text("note")
	}
	if t, _ := p.get("task").(int64); t > 0 {
		v["task"] = t
	}
	if n, _ := p.get("comment").(int64); n > 0 {
		v["comment"] = n
	}
	if p.truthy("add.sandbox_allow") {
		kind, value, _ := strings.Cut(p.text("add.sandbox_allow"), " ")
		sandbox := map[string]any{"kind": kind, "value": value}
		if g := p.text("grant"); g == "once" || g == "always" {
			sandbox["grant"] = g
		}
		v["sandbox"] = sandbox
	}
	if asked := p.asked(); len(asked) > 0 && p.text("kind") != "bundle" {
		v["asked"] = asked
	}
	if p.text("kind") == "run" {
		v["run"] = e.runView(p)
	}
	if p.text("kind") == "secret" {
		v["secret"] = e.secretView(p)
	}
	if p.text("kind") == "hang" {
		v["hang"] = e.hangView(p)
	}
	if p.text("kind") == "bundle" {
		bundleCard(p, v)
	}
	if details != summaryOnly {
		v["changes"] = e.changes(p, details == withDryRun)
	}
	return v
}

func (p proposal) asked() map[string]any {
	asked := map[string]any{}
	for _, k := range []string{"vendor", "model", "effort", "group", "repo", "to"} {
		if p.truthy(k) {
			asked[k] = p.text(k)
		}
	}
	if keys, vals := p.sets(); len(keys) > 0 && p.text("kind") == "settings" {
		sets := map[string]any{}
		for _, k := range keys {
			sets[k] = vals[k]
		}
		asked["sets"] = sets
	}
	if keys, defaults := p.resets(); len(keys) > 0 && p.text("kind") == "settings" {
		resets := map[string]any{}
		for _, k := range keys {
			resets[k] = defaults[k]
		}
		asked["resets"] = resets
	}
	return asked
}

// bundleCard puts on v what a bundle's card shows beside its changes: saw, the lines of what the lead saw, and follows, the team template
// it names (one no longer shipped keeps its key for its title).
func bundleCard(p proposal, v map[string]any) {
	var saw []any
	for i := 1; i <= 3; i++ {
		if l := p.text(fmt.Sprintf("saw.%d", i)); l != "" {
			saw = append(saw, l)
		}
	}
	if len(saw) > 0 {
		v["saw"] = saw
	}
	name := p.text("template")
	if name == "" {
		return
	}
	c, ok := teamcatalogue.Shipped().Team(name)
	v["follows"] = map[string]any{"name": name, "title": map[bool]string{true: c.Title, false: name}[ok]}
}

// changes is Proposal.changes: each step in apply order, a context step once per file with the text it sets and the version it compares to.
func (e *Env) changes(p proposal, dry bool) []any {
	out := []any{}
	var previous map[int]map[string]int64
	if (p.state == "approved" || p.state == "rejected") && (p.text("kind") == "context" || p.text("kind") == "bundle") {
		previous = protected.New(e.Home).ProposalContext(p.text("id"), p.subject(), p.state)
	}
	for step, it := range p.steps() {
		kind, agent, lines := it.text("kind"), it.text("agent"), changeLines(it)
		keys, vals := it.sets()
		if kind != "context" || len(keys) == 0 {
			c := map[string]any{"kind": kind, "agent": agent, "diff": strings.Join(lines, "\n")}
			if job := it.text("job"); job != "" && kind == "add" {
				c["job"] = job
			}
			if kind == "retire" && p.state == "open" && dry {
				e.retireStep(c, agent)
			}
			out = append(out, c)
			continue
		}
		key := ""
		if p.waits() {
			key, _ = paths.AgentKeyIn(e.DB, agent) // "" for one the same bundle adds: it has no text yet
		}
		for i, file := range keys {
			c := map[string]any{"kind": kind, "agent": agent, "file": file, "diff": lines[i]}
			var after string
			if json.Unmarshal([]byte(vals[file]), &after) == nil {
				c["after"] = strings.TrimSpace(after) // as SetInstruction keeps it
			}
			if key != "" && slices.Contains(team.InstructionParts, file) {
				if before, ok := e.instructionNow(key, file); ok {
					c["before"] = before
				}
			}
			if id, ok := previous[step][file]; ok {
				if before, err := db.InstructionTextByID(e.DB, id, file); err == nil {
					c["before"] = before
				}
			}
			out = append(out, c)
		}
	}
	return out
}

// instructionNow is the text of the agent's (its key) part in force, "" for none; ok false when it cannot be read.
func (e *Env) instructionNow(agent, part string) (string, bool) {
	owner, err := db.InstructionOwner(e.DB, agent, part)
	if err != nil {
		return "", false
	}
	text, err := db.InstructionText(e.DB, owner, part)
	return text, err == nil
}

// secretView is a secret proposal's ask: the scope, and each name with its change (op add, remove or mode), whether its value is a file,
// the mode it is kept in after (runs_only; a remove's, the mode kept now), a mode change's mode before (from_runs_only) and, when the
// agent (or its workspace) keeps it already (an add in its mode, a move in its mode before), since when.
func (e *Env) secretView(p proposal) map[string]any {
	ask := p.secretAsk()
	kept := map[bool]map[string]int64{false: {}, true: {}}
	if target, err := team.SecretTarget(e.DB, p.text("agent"), ask.scope); err == nil && target != "" {
		for _, runs := range []bool{false, true} { // one that cannot be read shows as not kept: the answer then asks its value
			if at, err := team.SecretsAt(e.Home, ask.scope, target, runs); err == nil {
				kept[runs] = at
			}
		}
	}
	rows := make([]any, 0, len(ask.adds)+len(ask.remove)+len(ask.toRuns)+len(ask.toEnv))
	row := func(n, op string, runs, keptIn bool) map[string]any { // keptIn: the mode whose kept one it names
		r := map[string]any{"name": n, "op": op, "file": ask.files[n], "runs_only": runs}
		if at, ok := kept[keptIn][n]; ok {
			r["kept_at"] = ts(at)
		}
		rows = append(rows, r)
		return r
	}
	for _, n := range ask.adds {
		row(n, "add", ask.runs, ask.runs)
	}
	for _, n := range ask.toRuns {
		row(n, "mode", secrets.ForRuns, secrets.ForSessions)["from_runs_only"] = false
	}
	for _, n := range ask.toEnv {
		row(n, "mode", secrets.ForSessions, secrets.ForRuns)["from_runs_only"] = true
	}
	for _, n := range ask.remove {
		_, runs := kept[true][n]
		row(n, "remove", runs, runs)
	}
	return map[string]any{"scope": ask.scope, "names": rows}
}

// runView is a run proposal's run: its command, cwd and risk marks, and once the approve started it, the run, with its last rows once it ended.
func (e *Env) runView(p proposal) map[string]any {
	command, cwd := p.runCommand()
	home, _ := os.UserHomeDir()
	risks := cmdruns.Risks(command, cwd, home)
	if risks == nil {
		risks = []string{}
	}
	v := map[string]any{"command": command, "cwd": cwd, "risks": risks, "secrets": p.runSecrets()}
	if r, ok, err := cmdruns.OfProposalRun(e.DB, p.wireID); err == nil && ok {
		v["state"], v["terminal"], v["started"] = r.State, r.Terminal, ts(r.Started)
		if r.Ended > 0 {
			v["ended"] = ts(r.Ended)
		}
		if r.Exit != nil {
			v["exit"] = *r.Exit
		}
		if r.Output != "" {
			v["output"] = r.Output
		}
		addRemovedDevice(v, r)
	}
	return v
}

// proposalList is proposal.list: what waits for the founder, oldest first, then what settled in the last 7 days (at most 50), newest first.
// With a state, only that state in the same order, with neither bound.
func (e *Env) proposalList(c *rpc.Conn, params map[string]any) (any, error) {
	var only string
	if v, has := params["state"]; has {
		s, ok := v.(string)
		if !ok {
			return nil, rpc.BadParam("state is text", "state")
		}
		only = s
	}
	var waiting, settled []proposal
	for _, p := range e.proposalsForCaller(c) {
		if only != "" && p.state != only {
			continue
		}
		if p.waits() {
			waiting = append(waiting, p)
		} else {
			settled = append(settled, p)
		}
	}
	sort.SliceStable(waiting, func(i, j int) bool {
		a, b := waiting[i], waiting[j]
		return a.created < b.created || (a.created == b.created && a.wireID < b.wireID)
	})
	sort.SliceStable(settled, func(i, j int) bool {
		a, b := settled[i], settled[j]
		return a.settled > b.settled || (a.settled == b.settled && a.wireID > b.wireID)
	})
	if only == "" {
		since := time.Now().Add(-settledWindow).Unix()
		kept := settled[:0]
		for _, p := range settled {
			if p.settled >= since && len(kept) < settledMax {
				kept = append(kept, p)
			}
		}
		settled = kept
	}
	out := []any{}
	for _, p := range append(waiting, settled...) {
		out = append(out, e.proposalView(p))
	}
	return map[string]any{"proposals": out}, nil
}

// cut is s at most n characters long.
// ProposalView is the Proposal proposal.list shows for the stored proposal with this id, nil for one it never lists (a human's own change, a state the
// wire has no word for).
func (e *Env) ProposalView(pid string) map[string]any {
	for _, p := range e.proposals() {
		if p.text("id") == pid {
			return e.proposalView(p)
		}
	}
	return nil
}

// ProposalList is every proposal proposal.list can show, as it shows it, in no bound and by wire id: what a change in the store is told from.
func (e *Env) ProposalList(includeChanges bool) []map[string]any {
	ps := e.proposals()
	sort.SliceStable(ps, func(i, j int) bool { return ps[i].wireID < ps[j].wireID })
	out := make([]map[string]any, 0, len(ps))
	seen := map[int64]int{}
	details := summaryOnly
	if includeChanges {
		details = withoutDryRun
	}
	for _, p := range ps {
		v := e.proposalViewOf(p, details)
		if at, dup := seen[p.wireID]; dup { // two files with one id: the later one stands, in the earlier one's place
			out[at] = v
			continue
		}
		seen[p.wireID] = len(out)
		out = append(out, v)
	}
	return out
}
