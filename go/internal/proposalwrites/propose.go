package proposalwrites

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
)

// proposable are the kinds `hl propose` raises from a session: the roster changes, an agent's settings, schedule and sandbox list,
// a command, a workspace's kept rules, and secrets the agent lacks.
var proposable = []string{"add", "retire", "rename", "team", "context", "settings", "schedule", "run", "sandbox", "rules", "secret"}

// alone are the kinds no bundle holds.
var alone = []string{"run", "sandbox", "rules", "secret", "hang", "call"}

// maxSteps bounds a team diff.
const maxSteps = 40

func refuse(format string, a ...any) (any, error) {
	return nil, rpc.Refused(fmt.Sprintf(format, a...), "proposal", "")
}

func argStr(m map[string]any, k string) string { s, _ := m[k].(string); return s }

// argList reads `members`: a list, or the comma text a diff file may hold.
func argList(v any) []string {
	var out []string
	switch x := v.(type) {
	case string:
		for _, m := range strings.Split(x, ",") {
			if m != "" {
				out = append(out, m)
			}
		}
	case []any:
		for _, m := range x {
			if s, _ := m.(string); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

// badName is whether name cannot be the agent a proposal of kind names: a new one (add) is workspace/name, a workspace (team) one word, any other
// either.
func badName(kind, name string) bool {
	ws, agent, inWorkspace := strings.Cut(name, "/")
	if kind == "add" || inWorkspace && kind != "team" {
		return !inWorkspace || ws == "" || agent == "" || strings.ContainsAny(agent, "/.")
	}
	return strings.ContainsAny(name, "/.")
}

// agentOf is what word names for the proposer by, a bare name looked for in by's own workspace first, as an address is: the
// workspace/name of an agent registered holds that is not made yet (a bundle's add), else an agent's key, else word itself.
func (e *Env) agentOf(by, word string, registered []string) string {
	w, err := addr.Of(e.DB, paths.WhoKey(e.Home, by), "")
	if err != nil {
		return word
	}
	if ws, _, _ := paths.AgentNamed(e.DB, w.Key); ws != "" && !strings.Contains(word, "/") && slices.Contains(registered, ws+"/"+word) {
		return ws + "/" + word
	}
	if k, err := addr.Resolve(e.DB, w, word); err == nil && actor.KindOf(k) == actor.Agent {
		return k
	}
	return word
}

// teamNames are a team's members' full names, or why not: nothing may exist yet in the roster.
func (e *Env) teamNames(name string, members []string, repos map[string]string, exists func(string) bool) ([]string, string) {
	if len(members) == 0 {
		return nil, "a workspace needs at least one member (--member); one agent is `hl propose add`"
	}
	var full []string
	for _, m := range members {
		bare := strings.TrimPrefix(m, name+"/")
		if textsafe.HasUnsafe(bare) || strings.ContainsAny(bare, "/,. ") {
			return nil, fmt.Sprintf("bad agent name: %q", m)
		}
		full = append(full, name+"/"+bare)
	}
	if textsafe.HasUnsafe(name) || strings.ContainsAny(name, "/, ") {
		return nil, fmt.Sprintf("bad agent name: %q", name)
	}
	seen := map[string]bool{}
	for _, n := range full {
		if seen[n] || n == name {
			return nil, "a member is named twice"
		}
		seen[n] = true
	}
	var taken []string
	for _, n := range append([]string{name}, full...) {
		if exists(n) {
			taken = append(taken, n)
		}
	}
	if len(taken) > 0 {
		return nil, strings.Join(taken, ", ") + " already an agent"
	}
	var stray []string
	for m := range repos {
		if !slices.Contains(full, m) && m != name {
			stray = append(stray, m)
		}
	}
	if len(stray) > 0 {
		slices.Sort(stray)
		return nil, fmt.Sprintf("a repo was given for %s, who is not a member", strings.Join(stray, ", "))
	}
	t, err := team.LoadTeam(e.Home)
	if err != nil {
		return nil, fmt.Sprintf("the team cannot be read (%v)", err)
	}
	if _, ok := t.Teams[name]; ok {
		return nil, fmt.Sprintf("workspace %s already exists", name)
	}
	var listed []string
	for _, n := range append([]string{name}, full...) {
		if _, ok := t.Agents[n]; ok {
			listed = append(listed, n)
		}
	}
	if len(listed) > 0 {
		return nil, strings.Join(listed, ", ") + " already an agent"
	}
	// the names the roster checks when it registers them, so an approve does not meet a refusal a proposal could have had
	if err := names.Check(e.DB, names.Workspace, name, 0); err != nil {
		return nil, err.Error()
	}
	for _, n := range full {
		bare := strings.TrimPrefix(n, name+"/")
		if bare == name {
			return nil, fmt.Sprintf("%s: an agent may not have its workspace's name", n)
		}
		if bare == names.Lead {
			return nil, fmt.Sprintf("%s: the team's first agent is made with it, so a member is not named %s", n, names.Lead)
		}
		if err := names.Check(e.DB, names.Agent, bare, 0); err != nil {
			return nil, err.Error()
		}
	}
	return full, ""
}

// draft checks one change against the roster `registered` and returns it as a proposal, or why not.
func (e *Env) draft(actor, kind string, args map[string]any, why string, registered []string) (*Prop, string) {
	name := argStr(args, "name")
	// registered is keys: a name is an agent when it resolves to one of them
	exists := func(n string) bool { return slices.Contains(registered, paths.WhoKey(e.Home, n)) }
	if kind != "add" && kind != "team" { // these name an agent there is; add and team name one to make
		name = e.agentOf(actor, name, registered)
	}
	str := func(k string) string { return argStr(args, k) }
	why = strings.TrimSpace(why)
	if !slices.Contains(proposable, kind) {
		return nil, fmt.Sprintf("kind %q is not raised this way yet: one of %s", kind, kindWords(proposable))
	}
	if kind == "add" && badName(kind, name) {
		return nil, fmt.Sprintf("a new agent is named as workspace/name: not %q", name)
	}
	if name == "" || badName(kind, name) || textsafe.HasUnsafe(name) {
		return nil, fmt.Sprintf("bad agent name: %q", name)
	}
	if why == "" {
		return nil, "say why: the owner is being asked to decide, not to rubber-stamp"
	}
	to, groupName, repo := str("to"), str("group"), str("repo")
	var full []string
	repos := map[string]string{}
	if raw, ok := args["repos"].(map[string]any); ok {
		for k, v := range raw {
			repos[k], _ = v.(string)
		}
	}
	switch kind {
	case "team":
		var msg string
		if full, msg = e.teamNames(name, argList(args["members"]), repos, exists); msg != "" {
			return nil, msg
		}
	case "add":
		if exists(name) {
			return nil, fmt.Sprintf("%s is already an agent", name)
		}
	default:
		if !exists(name) {
			return nil, fmt.Sprintf("%s is not an agent", name)
		}
	}
	if kind == "rename" {
		if strings.Contains(name, "/") { // not a key: agentOf found it among the adds
			return nil, fmt.Sprintf("%s is added by this bundle: give it the new name in its add", name)
		}
		if to == "" || strings.ContainsAny(to, "/.") {
			return nil, "a rename needs a new name (--to)"
		}
		if textsafe.HasUnsafe(to) {
			return nil, fmt.Sprintf("bad agent name: %q", to)
		}
		var ws int64 // name is the agent's key here
		if err := e.DB.QueryRow("SELECT workspace FROM agents WHERE 'a' || id = ?", name).Scan(&ws); err == nil {
			if err := names.Check(e.DB, names.Agent, to, ws); err != nil {
				return nil, err.Error()
			}
		}
	}
	if groupName != "" {
		if kind != "add" {
			return nil, "only a new agent names its group: an agent there is moves with `hl group move`"
		}
		var err error
		if groupName, err = team.GroupName(groupName); err != nil {
			return nil, err.Error()
		}
	}
	if eff := str("effort"); eff != "" {
		if why := settingsreg.EffortProblem(eff); why != "" {
			return nil, why
		}
	}
	if v := str("vendor"); v != "" {
		if err := team.CheckVendor(v); err != nil {
			return nil, err.Error()
		}
	}
	sets := map[string]string{}
	if raw, ok := args["sets"].(map[string]any); ok {
		for k, v := range raw {
			s, _ := v.(string)
			sets[k] = s
		}
	}
	was := map[string]string{} // a setting's value when proposed, so the request reads old -> new
	if kind == "settings" {
		var why string
		if sets, was, why = e.stepSettings(name, sets); why != "" {
			return nil, why
		}
	}
	if kind == "context" {
		if len(sets) == 0 {
			return nil, "name role, base or rules, with the whole new text"
		}
		var texts [][2]string
		for fn, text := range sets {
			texts = append(texts, [2]string{fn, text})
		}
		slices.SortFunc(texts, func(a, b [2]string) int { return strings.Compare(a[0], b[0]) })
		if why := contextProblem(texts); why != "" {
			return nil, why
		}
	}
	if kind == "add" && repo == "" {
		ws, _, _ := strings.Cut(name, "/")
		repo = team.NewRoster(e.Home).RepoOf(ws)
	}
	if kind == "add" && repo == "" {
		return nil, fmt.Sprintf("%s needs a repo: --repo <path>, as its workspace has no folder. Its worktree is made there; without one it never starts.", name)
	}
	if kind == "team" && repo == "" {
		return nil, fmt.Sprintf("workspace %s needs --repo <path>: its default folder, where its coordinator and every member that names no folder of its own work.", name)
	}
	if kind == "add" || kind == "team" {
		var why string
		if repo, why = e.checkout(actor, repo); why != "" {
			return nil, why
		}
		for n, r := range repos {
			if repos[n], why = e.checkout(actor, r); why != "" {
				return nil, why
			}
		}
	}
	var sched map[string]string
	if kind == "schedule" {
		var msg string
		if sched, msg = e.scheduleChange(name, args); msg != "" {
			return nil, msg
		}
	}
	prop, err := newProp(kind, name, actor, why)
	if err != nil {
		return nil, err.Error()
	}
	if kind == "run" {
		if len(sets) > 0 {
			return nil, "a run takes command and cwd, no sets"
		}
		if why := e.draftRun(actor, name, args, prop); why != "" {
			return nil, why
		}
	}
	for _, k := range []string{"action", "cron", "cron_was", "message", "message_was", "sid"} {
		if v, ok := sched[k]; ok {
			prop.set("set."+k, v)
		}
	}
	for _, kv := range [][2]string{{"group", groupName}, {"repo", repo}, {"model", str("model")}, {"effort", str("effort")}, {"to", to}, {"vendor", str("vendor")}} {
		if kv[1] != "" {
			prop.set(kv[0], kv[1])
		}
	}
	fns := make([]string, 0, len(sets))
	for fn := range sets {
		fns = append(fns, fn)
	}
	slices.Sort(fns)
	for _, fn := range fns {
		v := sets[fn]
		if kind == "context" { // a proposal file holds no line break: the context is kept as one line of JSON, non-ASCII escaped
			v = jsontext.Spaced(v, false, true)
		}
		prop.set("set."+fn, v)
		if old, ok := was[fn]; ok {
			prop.set("was."+fn, old)
		}
	}
	if len(full) > 0 {
		prop.set("members", strings.Join(full, ","))
		for _, n := range full {
			r := repos[n]
			if r == "" {
				r = repo // the workspace's folder
			}
			prop.set("repo."+n, r)
		}
	}
	return prop, ""
}

// checkout is the repo a new agent works in as it is kept: absolute, a relative one taken from the proposer's own repo, and refused ("" and
// why) unless it is an existing git checkout, since a spawn resolves a bad path to one where no worktree can be made. "" stays "".
func (e *Env) checkout(actor, repo string) (string, string) {
	if repo == "" {
		return "", ""
	}
	path := repo
	if !filepath.IsAbs(path) {
		base := team.NewRoster(e.Home).RepoOf(actor)
		if base == "" || !filepath.IsAbs(base) {
			return "", fmt.Sprintf("repo %s is a relative path and %s has no repo to take it from: give the absolute path of the checkout", repo, actor)
		}
		path = filepath.Join(base, path)
	}
	path = filepath.Clean(path)
	if why := team.CheckoutProblem(path); why != "" {
		return "", fmt.Sprintf("repo %s %s (%s): give the absolute path of a git checkout", repo, why, path)
	}
	return path, ""
}

// applyRepoProblem checks a kept repo again when the proposal is applied: it may predate the check at raising, or the checkout may be gone.
func applyRepoProblem(repo string) string {
	if repo == "" {
		return ""
	}
	if why := team.CheckoutProblem(repo); why != "" {
		return fmt.Sprintf("repo %s %s: reject this proposal and raise it again with the absolute path of a git checkout", repo, why)
	}
	return ""
}

// newProp is a proposal's header: a fresh id, what it is about, who asks and why.
func newProp(kind, agent, actor, why string) (*Prop, error) {
	idb := make([]byte, 4)
	if _, err := rand.Read(idb); err != nil {
		return nil, err
	}
	p := &Prop{}
	for _, kv := range []yamlcompat.Pair{
		{Key: "id", Val: hex.EncodeToString(idb)}, {Key: "kind", Val: kind}, {Key: "agent", Val: agent},
		{Key: "requested_by", Val: actor}, {Key: "why", Val: why}, {Key: "created", Val: time.Now().Unix()}, {Key: "state", Val: string(stateOpen)},
	} {
		p.set(kv.Key, kv.Val)
	}
	return p, nil
}

// raised writes the proposal down outside the transaction; the Effect only records the reply.
func (e *Env) raised(c *rpc.Conn, prop *Prop, said string) (any, error) {
	return e.raisedAs(c, prop, said, nil)
}

// raisedAs is raised; approver, the owner whose comment an agent named as their OK, decides it at once, as the owner's own ask is.
func (e *Env) raisedAs(c *rpc.Conn, prop *Prop, said string, approver *rpc.Caller) (any, error) {
	if err := e.writeDown(c, prop); err != nil {
		return nil, err
	}
	if c.Caller.Role == "agent" && approver == nil { // one an owner's OK decides at once asks nobody
		e.pushRunTurn(prop, c.Caller.Actor())
	}
	who := c.Caller
	if approver != nil {
		who = *approver
	}
	if who.Role == "owner" {
		// The founder's own change is applied at once: the gate stops an agent changing the roster on its own, and asking the founder to approve
		// what they just typed is ceremony. It goes through decide, so the approval is on record as any other's; a failed apply stays listed.
		const tellProposer = false
		done, applied, err := e.decide(prop.id(), "approved", who, "", prop.subject(), nil, nil, "", tellProposer)
		if err != nil {
			return nil, err
		}
		if !done {
			return refuse("proposal %s was written down but not applied: %s", prop.id(), applied)
		}
		said = fmt.Sprintf("proposal %s applied: %s", prop.id(), applied)
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "proposal": proposalNumber(prop.id()), "said": said}, nil
	})
}

// writeDown keeps a proposal c raises, with the task its agent is doing.
func (e *Env) writeDown(c *rpc.Conn, prop *Prop) error {
	if c.Caller.Role == "agent" {
		// The task the agent is doing as it asks, so the task's conversation shows the ask where it was made.
		if tid, err := db.DoingTask(e.DB, c.Caller.Actor()); err != nil {
			e.logf("proposal %s: the task %s is doing cannot be read, so it names none: %v", prop.id(), c.Caller.Actor(), err)
		} else if tid != 0 {
			prop.set("task", tid)
		}
	}
	if err := e.save(prop); err != nil {
		_, refused := refuse("could not write the proposal down, so nothing was raised: %v", err)
		return refused
	}
	return nil
}

// proposeMethod is proposal.propose: check what was asked for and write it down for the founder. Nothing changes yet.
func (e *Env) proposeMethod(c *rpc.Conn, params map[string]any) (any, error) {
	args, _ := params["args"].(map[string]any)
	if argStr(params, "kind") == bundle {
		changes, _ := args["changes"].([]any)
		return e.proposeBundle(c, changes, argStr(params, "why"), args)
	}
	switch kind := argStr(params, "kind"); kind {
	case "rules", "sandbox", "settings":
		return e.proposeSettings(c, kind, args, argStr(params, "why"))
	case "secret":
		prop, why, err := e.draftSecret(c.Caller.Actor(), args, argStr(params, "why"))
		if err != nil {
			return nil, err
		}
		if why != "" {
			return refuse("%s", why)
		}
		return e.raised(c, prop, fmt.Sprintf("proposal %s raised: the owner is asked for the values, and you are told the names saved, never a value.", prop.id()))
	}
	prop, why := e.draft(c.Caller.Actor(), argStr(params, "kind"), args, argStr(params, "why"), paths.ListAgents(e.Home))
	if why != "" {
		return refuse("%s", why)
	}
	return e.raised(c, prop, fmt.Sprintf(raisedWords, prop.id()))
}

// proposeBundle is proposal.propose of kind bundle: a whole team diff, each step judged against the roster the steps before it leave, in the
// order they are applied. args may name the team template it follows (template) and say what the lead saw (saw), and an add step its job.
func (e *Env) proposeBundle(c *rpc.Conn, raw []any, why string, args map[string]any) (any, error) {
	why = strings.TrimSpace(why)
	if why == "" {
		return refuse("say why: the owner is being asked to decide, not to rubber-stamp")
	}
	if len(raw) == 0 {
		return refuse("a bundle needs at least one change")
	}
	if len(raw) > maxSteps {
		return refuse("a bundle is at most %d changes; split it", maxSteps)
	}
	shown, msg := bundleShown(args)
	if msg != "" {
		return refuse("%s", msg)
	}
	type step struct {
		n    int
		kind string
		args map[string]any
	}
	var steps []step
	settingsOf := map[string]bool{} // each step's was is read before any is applied
	for i, r := range raw {
		ch, _ := r.(map[string]any)
		kind := argStr(ch, "kind")
		if msg := stepProblem(ch); msg != "" {
			return refuse("change %d%s", i+1, msg)
		}
		if name := argStr(ch, "name"); kind == "settings" {
			if settingsOf[name] {
				return refuse("change %d: one settings change per agent: put %s's settings in one", i+1, name)
			}
			settingsOf[name] = true
		}
		steps = append(steps, step{i + 1, kind, ch})
	}
	slices.SortStableFunc(steps, func(a, b step) int { return stepIndex(a.kind) - stepIndex(b.kind) })
	now := paths.ListAgents(e.Home)
	registered := now
	var flat []yamlcompat.Pair
	unroled := map[string]int{}    // an add's own role is a context step: the bundle's why is said of all its changes
	folders := map[string]string{} // the folder of each workspace a step before makes, which a hire that names none works in
	for n, s := range steps {
		ws, _, _ := strings.Cut(argStr(s.args, "name"), "/")
		if s.kind == "add" && argStr(s.args, "repo") == "" && folders[ws] != "" {
			s.args["repo"] = folders[ws]
		}
		job := argStr(s.args, "job")
		delete(s.args, "job")
		d, msg := e.draft(c.Caller.Actor(), s.kind, s.args, why, registered)
		if msg != "" {
			return refuse("change %d (%s %s): %s", s.n, kindWord(s.kind), argStr(s.args, "name"), msg)
		}
		if job != "" {
			d.set("job", strings.TrimSpace(job))
		}
		switch s.kind {
		case "team":
			folders[ws] = d.str("repo")
		case "add":
			if folders[ws] == "" && team.NewRoster(e.Home).RepoOf(ws) == "" { // the add that makes the workspace names its default
				folders[ws] = d.str("repo")
			}
			unroled[d.str("agent")] = s.n
		case "context":
			if d.has("set.role") {
				delete(unroled, d.str("agent"))
			}
		}
		for _, kv := range d.pairs {
			switch kv.Key {
			case "id", "requested_by", "why", "created", "state":
			default:
				flat = append(flat, yamlcompat.Pair{Key: fmt.Sprintf("i%d.%s", n+1, kv.Key), Val: kv.Val})
			}
		}
		registered = rosterAfter(registered, d)
	}
	if len(unroled) > 0 {
		name := slices.Min(slices.Collect(maps.Keys(unroled)))
		return refuse(`change %d (add %s): give its role in the same bundle: {"kind":"context","name":%q,"sets":{"role":"..."}}`, unroled[name], name, name)
	}
	out, err := newProp(bundle, fmt.Sprintf("%d changes", len(steps)), c.Caller.Actor(), why)
	if err != nil {
		return nil, err
	}
	for _, kv := range append(flat, shown...) {
		out.set(kv.Key, kv.Val)
	}
	return e.raised(c, out, fmt.Sprintf("proposal %s raised: %d changes, decided once and applied together or not at all. Nothing changes until the owner decides it; you are told how it went.", out.id(), len(steps)))
}

// stepProblem is why a bundle's change ch cannot be a step, after its number ("" when it can): its kind and name, the arguments it may
// take, and a job only on an add.
func stepProblem(ch map[string]any) string {
	known := []string{"kind", "name", "group", "repo", "model", "to", "effort", "vendor", "response", "relation", "members", "repos", "sets", "job"}
	kind := argStr(ch, "kind")
	if kind == "" || argStr(ch, "name") == "" {
		return " needs a kind and a name"
	}
	if slices.Contains(alone, kind) {
		return fmt.Sprintf(": a %s is proposed alone (hl propose %s), never in a bundle", kind, kind)
	}
	if !slices.Contains(itemKinds, kind) {
		return ": kind must be one of " + kindWords(slices.DeleteFunc(slices.Clone(itemKinds), func(k string) bool { return slices.Contains(alone, k) }))
	}
	var extra []string
	for k := range ch {
		if !slices.Contains(known, k) {
			extra = append(extra, k)
		}
	}
	if len(extra) > 0 {
		slices.Sort(extra)
		return ": not an argument: " + strings.Join(extra, ", ")
	}
	if job, has := ch["job"]; has {
		line, _ := job.(string)
		if kind != "add" || !shownLine(line) {
			return fmt.Sprintf(": job is an add's, one line of at most %d characters", maxShownLine)
		}
	}
	return ""
}

// maxShownLine is the most characters a bundle's saw line or an add's job holds: one line on the card.
const maxShownLine = 120

func shownLine(s string) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsAny(s, "\r\n") && !textsafe.HasUnsafe(s) && utf8.RuneCountInString(s) <= maxShownLine
}

// bundleShown is what a bundle's card shows beside its changes, as the proposal keeps it: template, the team template it follows, which must be
// shipped, and saw.1 to saw.3, the lines of what the lead saw, two or three when given. msg says why args cannot be kept.
func bundleShown(args map[string]any) ([]yamlcompat.Pair, string) {
	var out []yamlcompat.Pair
	if v, has := args["template"]; has {
		name, _ := v.(string)
		if _, ok := teamcatalogue.Shipped().Team(name); !ok {
			return nil, fmt.Sprintf("no team template %q: hl team templates lists them", name)
		}
		out = append(out, yamlcompat.Pair{Key: "template", Val: name})
	}
	if v, has := args["saw"]; has {
		lines, _ := v.([]any)
		if len(lines) < 2 || len(lines) > 3 {
			return nil, "saw is two or three lines"
		}
		for i, l := range lines {
			line, _ := l.(string)
			if !shownLine(line) {
				return nil, fmt.Sprintf("saw line %d is one line of at most %d characters", i+1, maxShownLine)
			}
			out = append(out, yamlcompat.Pair{Key: fmt.Sprintf("saw.%d", i+1), Val: strings.TrimSpace(line)})
		}
	}
	return out, ""
}

// rosterAfter is the roster once the step d has been applied.
func rosterAfter(registered []string, d *Prop) []string {
	names := map[string]bool{}
	for _, n := range registered {
		names[n] = true
	}
	switch d.kind() {
	case "add":
		names[d.str("agent")] = true
	case "team":
		names[d.str("agent")] = true
		for _, m := range d.members() {
			names[m] = true
		}
	case "retire":
		delete(names, d.str("agent"))
	} // a rename keeps the agent's key, which is what registered holds
	out := make([]string, 0, len(names))
	for n := range names {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func proposalNumber(pid string) int64 {
	n, _ := hexNum(pid)
	return n
}
