package reads

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/internal/status"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// roleLine is the first line of the agent's role that is not blank and not a heading, as one line.
func (e *Env) roleLine(name string) string {
	b, err := team.AgentInstruction(e.DB, name, db.PartRole)
	if err != nil {
		return ""
	}
	for _, ln := range strings.Split(b, "\n") {
		if t := strings.TrimSpace(ln); t != "" && !strings.HasPrefix(strings.TrimLeft(ln, " \t"), "#") {
			return textsafe.Cut(oneline(t), 160)
		}
	}
	return ""
}

// noView is the state word of an agent the tick has stored no view for (x-state-words in contract/spec/core.json).
const noView = "no_terminal"

// viewOf is the stored view of an agent (agent_view) with the fields read beside it when x is given (agents.list, agent.get). An agent with no
// stored view yet gets what can be read without the tick's judgement of its screen: no terminal is known for it, so its
// state is the spec's word for that.
func (e *Env) viewOf(name string, stored map[string]json.RawMessage, x *viewCtx) (json.RawMessage, error) {
	view, err := e.viewMap(name, stored, x)
	if err != nil {
		return nil, err
	}
	return json.Marshal(view)
}

func (e *Env) viewMap(name string, stored map[string]json.RawMessage, x *viewCtx) (map[string]any, error) {
	v, err := e.baseViewOf(name, stored)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(bytes.NewReader(v))
	dec.UseNumber()
	var view map[string]any
	if err := dec.Decode(&view); err != nil {
		return nil, err
	}
	defaultServerPages(view)
	if x != nil {
		if err := e.addFields(name, view, x); err != nil {
			return nil, err
		}
		WithIdent(view, name, x.ids)
	}
	return view, nil
}

// defaultServerPages marks listeners saved before page detection as unverified.
func defaultServerPages(view map[string]any) (changed bool) {
	servers, _ := view["servers"].([]any)
	for _, entry := range servers {
		server, ok := entry.(map[string]any)
		if !ok {
			continue
		}
		if _, hasPage := server["page"]; !hasPage {
			server["page"] = false
			changed = true
		}
	}
	return changed
}

func (e *Env) baseViewOf(name string, stored map[string]json.RawMessage) (json.RawMessage, error) {
	if v, ok := stored[name]; ok {
		return v, nil
	}
	view := map[string]any{
		"name": name, "role": e.roleLine(name), "model": nil, "effort": nil, "state": noView, "state_detail": "",
		"state_since": nil, "wall_reason": nil, "background_since": nil, "background": []any{}, "servers": []any{}, "screens": []any{}, "would_wake": false,
		"account": nil, "task": nil, "cache_until": nil, "has_dialog": false, "parent": nil,
		"status": status.Status{State: status.Off, Reason: status.None, Text: "no terminal"}.Map(),
	}
	cur, err := queryOne(e.DB, "SELECT t.id, t.title FROM agent_state a JOIN tasks t ON t.id = a.current_task WHERE a.agent = ?", name)
	if err != nil {
		return nil, err
	}
	if cur != nil {
		view["task"] = map[string]any{"id": cur.i("id"), "title": cur.str("title")}
	}
	return json.Marshal(view)
}

func (e *Env) storedViews() (map[string]json.RawMessage, error) {
	rows, err := query(e.DB, "SELECT agent, view FROM agent_view ORDER BY agent")
	if err != nil {
		return nil, err
	}
	out := make(map[string]json.RawMessage, len(rows))
	for _, r := range rows {
		out[r.str("agent")] = json.RawMessage(r.str("view"))
	}
	return out, nil
}

func (e *Env) agentsList(c *rpc.Conn, params map[string]any) (any, error) {
	status, ok := params["status"].(bool)
	if _, has := params["status"]; has && !ok {
		return nil, rpc.BadParam("status is true or false", "status")
	}
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	x, err := e.viewCtx()
	if err != nil {
		return nil, err
	}
	agents := []map[string]any{}
	person := viewer(c)
	for _, n := range e.listAgents() {
		if personSeat(x.ids, n) {
			continue
		}
		shown := seatShown(x.ids, n, person)
		v, err := e.listRow(shown, stored, x, status)
		if err != nil {
			return nil, err
		}
		if person == "" || x.ids[shown].Owner != person {
			hideOwnerOnly(v)
		}
		if shown != n {
			v = seatViewAs(v, n, x.ids)
		}
		agents = append(agents, v)
	}
	return map[string]any{"agents": agents}, nil
}

// listRow is an agent's row as agents.list sends it: its view with the fields read beside it, its folder and node, and
// with status what hl team draws of it too.
func (e *Env) listRow(n string, stored map[string]json.RawMessage, x *viewCtx, status bool) (map[string]any, error) {
	v, err := e.viewMap(n, stored, x)
	if err != nil {
		return nil, err
	}
	if status {
		if err := e.addStatusLine(x, n, v); err != nil {
			return nil, err
		}
	}
	v["folder"] = nil // the folder of its workspace it works in, as RepoOf
	if cfg, _ := x.roster.Read(n); cfg["repo"] != nil {
		v["folder"] = cfg["repo"]
	}
	if err := e.withLastAction(v, n, actions.KindAgentStart, actions.KindContinueChat); err != nil { // how its start ended, kept after the window that began it is closed
		return nil, err
	}
	if err := e.withDeviceMove(v, n); err != nil {
		return nil, err
	}
	v["node"] = nil // its session or task's machine, else the workspace or last session; nil before its first session
	if node := x.nodes[n]; node != "" {
		v["node"] = node
	}
	return v, nil
}

// AgentRows is the row agents.list sends for each agent it lists, by key, with views as the stored views: the agents topic sends a
// changed one as agent.changed, so a client that puts it in place of its listed row loses no field the list gave.
func (e *Env) AgentRows(views map[string]json.RawMessage) (map[string]map[string]any, error) {
	x, err := e.viewCtx()
	if err != nil {
		return nil, err
	}
	// A roster that cannot be read is an error, not an empty list: the topic would tell every agent removed.
	names, err := paths.ReadAgents(e.Home)
	if err != nil {
		return nil, err
	}
	out := make(map[string]map[string]any, len(names))
	for _, n := range names {
		if out[n], err = e.listRow(n, views, x, false); err != nil {
			return nil, fmt.Errorf("agent %s: %w", n, err)
		}
	}
	return out, nil
}

// addStatusLine adds what hl team draws of an agent beyond its view.
func (e *Env) addStatusLine(x *viewCtx, name string, view map[string]any) error {
	row := x.states[name]
	cfg, _ := x.roster.Read(name) // unreadable settings are doctor's to report
	view["started"], view["has_repo"], view["has_terminal"] = row != nil, truthy(cfg["repo"]), row != nil && row.Terminal.String != ""
	view["unreached"], view["task_waits"], view["wake_wait_reason"] = 0, []any{}, nil
	if err := e.addPlaces(x, name, row, view); err != nil {
		return err
	}
	if row == nil {
		return nil
	}
	var err error
	if view["unreached"], err = db.UnreachedCount(e.DB, name); err != nil {
		return err
	}
	if x.taskWaits == nil {
		if x.taskWaits, err = e.taskWaits(); err != nil {
			return err
		}
	}
	view["task_waits"] = []any{}
	if w := x.taskWaits[name]; w != nil {
		view["task_waits"] = w
	}
	if x.delivery == nil {
		return nil
	}
	why, err := x.delivery.WakeWaitReason(e.DB, name, row)
	if why != "" {
		view["wake_wait_reason"] = why
	}
	return err
}

// taskWaits is, by agent, the reason the tick recorded for each open task the agent acts on that waits, oldest first: read from the
// few tasks with a recorded hold, not from every task.
func (e *Env) taskWaits() (map[string][]any, error) {
	rows, err := query(e.DB, "SELECT t.id, m.value, "+db.ActingSQL("t")+" AS acting FROM meta m JOIN tasks t ON t.id = CAST(substr(m.name, 10) AS INTEGER) "+
		"AND m.name = 'taskhold:' || t.id WHERE m.name > 'taskhold:' AND m.name < 'taskhold;' AND "+db.OpenSQL+" ORDER BY t.id")
	if err != nil {
		return nil, err
	}
	out := map[string][]any{}
	for _, r := range rows {
		if why, ok := decodeObject(r.str("value"))["why"].(string); ok {
			out[r.str("acting")] = append(out[r.str("acting")], map[string]any{"task": r.i("id"), "words": why})
		}
	}
	return out, nil
}

func (e *Env) named(params map[string]any) (string, error) {
	name, ok := params["agent"].(string)
	if !ok || name == "" {
		return "", rpc.BadParam("agent is a name", "agent")
	}
	for _, n := range e.listAgents() {
		if n == name {
			return name, nil
		}
	}
	err := rpc.NotFoundError("no such agent: " + name)
	err.Data = map[string]any{"what": "agent", "name": name}
	return "", err
}

func (e *Env) agentGet(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := e.named(params)
	if err != nil {
		return nil, err
	}
	stored, err := e.storedViews()
	if err != nil {
		return nil, err
	}
	x, err := e.viewCtx()
	if err != nil {
		return nil, err
	}
	shown := seatShown(x.ids, name, viewer(c))
	raw, err := e.viewOf(shown, stored, x)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	extra, err := e.AgentDetailExtra(shown, OriginRepo)
	if err != nil {
		return nil, err
	}
	maps.Copy(out, extra)
	if person := viewer(c); person == "" || x.ids[shown].Owner != person {
		hideOwnerOnly(out)
	}
	if shown != name {
		out = seatViewAs(out, name, x.ids)
	}
	return out, nil
}

// AgentDetailExtra is what agent.get adds to the agent's row, with origin the GitHub repo of a recorded worktree
// (OriginRepo, or a memo of it).
func (e *Env) AgentDetailExtra(name string, origin func(recorded string) string) (map[string]any, error) {
	out := map[string]any{}
	st, err := queryOne(e.DB, "SELECT worktree, terminal, resume_session, closed_at FROM agent_state WHERE agent = ?", name)
	if err != nil {
		return nil, err
	}
	out["worktree"] = nil
	if path := st.str("worktree"); path != "" {
		var repo any
		if r := origin(path); r != "" {
			repo = r
		}
		out["worktree"] = map[string]any{"path": path, "branch": branchOf(path), "repo": repo}
	}
	cwd := worktreepaths.WorktreePath(st.str("worktree"))
	if _, _, onRunner := term.OnRunner(st.str("terminal")); onRunner && cwd == "" {
		cwd = worktreepaths.RecordedPath(st.str("worktree")) // its folder is on the runner, not on this disk
	}
	if cwd == "" {
		cwd, _ = os.UserHomeDir() // "" only on a machine with no home folder
	}
	out["cwd"] = cwd
	out["terminal"] = st.strOrNil("terminal")
	out["session_id"] = st.strOrNil("resume_session")
	row, err := db.GetAgentState(e.DB, name)
	if err != nil {
		return nil, err
	}
	out["account_label"] = nil
	if row != nil && row.Account.String != "" {
		out["account_label"] = team.AccountLabel(e.DB, row.Account.String)
	}
	out["session_open"] = team.SessionModeNow(row, func(string) bool { return false }) != ""
	if out["session_open"] == true {
		if unused, err := db.LaunchUnprompted(e.DB, name); err != nil {
			return nil, err
		} else if unused {
			out["session_unprompted"] = true
		}
	}
	if out["input_holders"], err = e.inputHolders(name); err != nil {
		return nil, err
	}
	out["account_pick"] = map[string]any{"account": nil, "reason": "this daemon does not place sessions yet"}
	if out["prompt"], err = e.openPrompt(name); err != nil {
		return nil, err
	}
	if out["macos_ask"], err = e.openMacAsk(name); err != nil {
		return nil, err
	}
	if vals, err := e.agentSettings(name); err == nil { // unreadable settings are doctor's to report; the detail still answers
		out["settings"] = vals
	}
	out["mcp_servers"] = e.mcpServers(name)
	out["project_rules"] = projectRules(cwd)
	return out, nil
}

// detailSettings are the keys of AgentDetail.settings (AgentSettingValues).
var detailSettings = []string{"model", "effort", "repo", "browser", "context_k", "sandbox", "sandbox_allow",
	"mode", "session_mode", "look"}

// agentSettings is AgentDetail.settings: the keys the settings page edits, as the agent file holds them, but the mode and effort a session starts with; and the session mode in
// force.
func (e *Env) agentSettings(name string) (map[string]string, error) {
	all, err := team.NewRoster(e.Home).SettingsOf(e.DB, name, "")
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(detailSettings)+1)
	for _, k := range detailSettings {
		out[k] = all[k]
	}
	out["session_mode_in_force"] = all["session_mode_in_force"]
	out["mode"], out["effort"] = all["mode_in_force"], all["effort_in_force"]
	return out, nil
}

// branchOf is the branch checked out at path, or "" when git cannot say.
func branchOf(path string) string {
	if b, ok := headBranch(path); ok {
		return b
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	out, err := gitrun.Command(ctx, "-C", path, "rev-parse", "--abbrev-ref", "HEAD").Output()
	if err != nil {
		return ""
	}
	return oneline(string(out))
}

// headBranch is what git rev-parse --abbrev-ref HEAD says at path, from the HEAD file of the repository or linked worktree rooted
// there: the branch, or HEAD when it is detached. False when the files do not say, and git is asked.
func headBranch(path string) (string, bool) {
	head := filepath.Join(path, ".git", "HEAD")
	if b, err := os.ReadFile(filepath.Join(path, ".git")); err == nil { // a linked worktree's .git is a file naming its git dir
		dir, ok := strings.CutPrefix(strings.TrimSpace(string(b)), "gitdir: ")
		if !ok {
			return "", false
		}
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(path, dir)
		}
		head = filepath.Join(dir, "HEAD")
	}
	b, err := os.ReadFile(head)
	if err != nil {
		return "", false
	}
	h := strings.TrimSpace(string(b))
	if ref, ok := strings.CutPrefix(h, "ref: refs/heads/"); ok && ref != "" && ref != ".invalid" { // .invalid: a reftable repository
		return ref, true
	}
	if len(h) >= 40 && strings.Trim(h, "0123456789abcdef") == "" {
		return "HEAD", true
	}
	return "", false
}

// inputHolders is the spec's InputHolder list: whoever holds the input, else the daemon. A hold idle past inputhold.IdleS
// no longer counts; reading does not delete it.
func (e *Env) inputHolders(name string) ([]any, error) {
	daemon := []any{map[string]any{"kind": "daemon", "name": "daemon", "since": nil}}
	r, err := queryOne(e.DB, "SELECT kind, name, since, last_typed FROM input_holders WHERE agent = ?", name)
	if err != nil || r == nil {
		return daemon, err
	}
	if time.Now().Unix()-r.i("last_typed") >= inputhold.IdleS {
		return daemon, nil
	}
	return []any{map[string]any{"kind": r.str("kind"), "name": r.str("name"), "since": ts(r["since"])}}, nil
}

const promptStaleS = 10

// AgentDetailKeyed are the tables keyed by agent that AgentDetailExtra reads, each read whole by AgentDetailRows.
var AgentDetailKeyed = []string{"agents", "agent_state", "agent_view", "input_holders", "prompt_blocks"}

var agentDetailKeyedSQL = map[string]sqltext.SQL{
	"agents":        "SELECT 'a' || id AS agent_key_, * FROM agents",
	"agent_state":   "SELECT agent AS agent_key_, * FROM agent_state",
	"agent_view":    "SELECT agent AS agent_key_, * FROM agent_view",
	"input_holders": "SELECT agent AS agent_key_, * FROM input_holders",
	"prompt_blocks": "SELECT agent AS agent_key_, * FROM prompt_blocks WHERE gone_at IS NULL",
}

// AgentDetailRows is, by agent key, its rows in AgentDetailKeyed, each as the table's name and its values: rows that are the same
// mean an AgentDetailExtra that reads the same from the database. The roster's rows come first, as "agents" and a NUL.
func (e *Env) AgentDetailRows() (map[string]string, error) {
	out := map[string]string{}
	for _, t := range AgentDetailKeyed {
		rows, err := query(e.DB, agentDetailKeyedSQL[t])
		if err != nil {
			return nil, err
		}
		for _, r := range rows {
			key := r.str("agent_key_")
			delete(r, "agent_key_")
			out[key] += t + "\x00" + fmt.Sprintf("%q", map[string]any(r)) + "\x00"
		}
	}
	return out, nil
}

// DetailDue is the next time (unix seconds) an agent.get answer changes with nothing written: an open prompt going stale (openPrompt)
// or an input hold going idle (inputHolders); 0 for none.
func (e *Env) DetailDue() (int64, error) {
	now := time.Now().Unix()
	r, err := queryOne(e.DB, "SELECT (SELECT MIN(last_seen) FROM prompt_blocks WHERE gone_at IS NULL AND last_seen >= ?) AS prompt, "+
		"(SELECT MIN(last_typed) FROM input_holders WHERE last_typed > ?) AS typed", now-promptStaleS, now-inputhold.IdleS)
	if err != nil || r == nil {
		return 0, err
	}
	var due int64
	if r.set("prompt") {
		due = r.i("prompt") + promptStaleS + 1
	}
	if r.set("typed") && (due == 0 || r.i("typed")+inputhold.IdleS < due) {
		due = r.i("typed") + inputhold.IdleS
	}
	return due, nil
}

var escOption = map[string]any{"key": "esc", "label": "Cancel (Esc)", "answer": "other", "highlighted": false}

func cancelOption() map[string]any {
	o := map[string]any{}
	for k, v := range escOption {
		o[k] = v
	}
	return o
}

// optionsOf is the choices prompt.answer takes as choice, by what the screen read.
func optionsOf(kind string, answerable bool, detail map[string]any) []any {
	switch kind {
	case "permission":
		if !answerable {
			return []any{}
		}
		if detail["source"] == "capture" { // hl screen asks for an app (prompts.AskCapture)
			once := "Allow once"
			if detail["kind"] == "control" { // a control grant lasts until the agent's Stop (screen.Env.AllowControl)
				once = "Allow until Stop"
			}
			out := []any{map[string]any{"key": "allow", "label": once, "answer": "yes", "highlighted": false}}
			if detail["offer_always"] == true {
				app, _ := detail["app"].(map[string]any)
				name, _ := app["name"].(string)
				out = append(out, map[string]any{"key": "always", "label": "Always allow " + name + ", for all agents", "answer": "yes", "highlighted": false})
			}
			return append(out, map[string]any{"key": "deny", "label": "Don't allow", "answer": "no", "highlighted": false})
		}
		if detail["source"] == "hook" || detail["source"] == "stream" { // asked through a call: allow or deny, nothing on a screen to escape from
			out := []any{map[string]any{"key": "allow", "label": "Allow", "answer": "yes", "highlighted": false}}
			if rule, _ := detail["rule"].(string); rule != "" && detail["offer_rule"] == true { // asked before (prompts.AskPermission)
				agent, _ := detail["agent"].(string)
				out[0].(map[string]any)["label"] = "Allow once"
				out = append(out, map[string]any{"key": "always", "label": "Always allow " + addr.Ref(agent) + " " + rule, "answer": "yes",
					"highlighted": false, "rule": rule})
			}
			return append(out, map[string]any{"key": "deny", "label": "Deny", "answer": "no", "highlighted": false})
		}
		return []any{
			map[string]any{"key": "yes", "label": "Yes", "answer": "yes", "highlighted": false},
			map[string]any{"key": "no", "label": "No", "answer": "no", "highlighted": false}, cancelOption()}
	case "question":
		out := []any{}
		opts, _ := detail["options"].([]any)
		for i, o := range opts {
			om, _ := o.(map[string]any)
			checked, _ := om["checked"].(bool)
			label, _ := om["label"].(string)
			out = append(out, map[string]any{"key": fmt.Sprint(i + 1), "label": label, "answer": "other", "highlighted": checked})
		}
		return append(out, cancelOption())
	}
	out := []any{}
	opts, _ := detail["options"].([]any)
	for _, o := range opts {
		pair, _ := o.([]any)
		if len(pair) < 2 {
			continue
		}
		out = append(out, map[string]any{"key": fmt.Sprint(pair[0]), "label": fmt.Sprint(pair[1]), "answer": "other", "highlighted": false})
	}
	return append(out, cancelOption())
}

// truthy is whether a decoded JSON value is set: not null, false, 0, "" or an empty array or object.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	}
	if n, ok := rpc.AsInt(v); ok {
		return n != 0
	}
	return true
}

func orNil(m map[string]any, k string) any {
	if s, ok := m[k].(string); ok && s != "" {
		return s
	}
	return nil
}

// openPrompt is the agent's open prompt as the spec's Prompt, while the screen watch has refreshed it within promptStaleS.
func (e *Env) openPrompt(name string) (any, error) {
	r, err := queryOne(e.DB, "SELECT * FROM prompt_blocks WHERE agent = ? AND gone_at IS NULL", name)
	if err != nil || r == nil || time.Now().Unix()-r.i("last_seen") > promptStaleS {
		return nil, err
	}
	return e.promptFor(promptOf(name, r))
}

// promptOf is a prompt_blocks row as the spec's Prompt.
func promptOf(name string, r row) map[string]any {
	detail := decodeObject(r.str("detail"))
	var panel []any
	json.Unmarshal([]byte(r.str("panel")), &panel)
	if panel == nil {
		panel = []any{}
	}
	since := r["first_seen"]
	if since == nil || r.i("first_seen") == 0 {
		since = r["last_seen"]
	}
	kind := r.str("kind")
	if kind == "dialog" {
		kind = promptKind(detail)
	}
	p := map[string]any{
		"id": r.str("fingerprint"), "agent": name, "kind": kind, "tool": orNil(detail, "tool"),
		"command": orNil(detail, "command"), "reason": orNil(detail, "reason"), "lines": panel,
		"options": optionsOf(r.str("kind"), r.i("answerable") != 0, detail), "since": ts(since),
		"multi": truthy(detail["multi_select"]),
	}
	if s := detail["source"]; s == "hook" || s == "stream" || s == "capture" {
		p["source"] = s
	}
	if app, ok := detail["app"].(map[string]any); ok && p["source"] == "capture" {
		p["app"] = map[string]any{"bundle": app["bundle"], "name": app["name"]}
		p["grant"] = "capture"
		if detail["kind"] == "control" {
			p["grant"] = "control"
		}
	}
	return p
}

// promptKind is the kind of dialog a prompt's options make: an exit confirmation is told by an option that exits.
func promptKind(detail map[string]any) string {
	var labels []string
	opts, _ := detail["options"].([]any)
	for _, o := range opts {
		if pair, _ := o.([]any); len(pair) >= 2 {
			labels = append(labels, fmt.Sprint(pair[1]))
		}
	}
	return term.DialogKind(labels)
}

// setText is v as text, "" when it is not set (null, "", 0, false, an empty array or object); true is "True", any other array or object its JSON.
func setText(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case bool:
		if t {
			return "True"
		}
		return ""
	case json.Number:
		if f, err := t.Float64(); err == nil && f == 0 {
			return ""
		}
		return t.String()
	case []any:
		if len(t) == 0 {
			return ""
		}
	case map[string]any:
		if len(t) == 0 {
			return ""
		}
	}
	b, _ := json.Marshal(v)
	return string(b)
}
