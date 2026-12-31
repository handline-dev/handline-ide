package team

import (
	"database/sql"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// Roster is the agents of one home: their rows in the agents table, their folders and the founder's grants.
type Roster struct {
	DB    db.Q
	Home  string
	Store *protected.Store
	// Models is the tools' model lists (ToolModels), for a read of many agents to hold them once; nil reads them each time.
	Models func() map[string][]agent.Model
	err    error // why the database could not be opened: every read and write says it
	memo   map[string]readResult
}

type readResult struct {
	cfg Config
	err error
}

// Remembering is this roster for one read of many agents: Read answers a name again from its first answer, so it is not kept past that
// read, whose later changes it would not see.
func (r *Roster) Remembering() *Roster {
	c := *r
	c.memo = map[string]readResult{}
	return &c
}

// NewRoster is the roster of home, on its database's shared handle. A home with no database has no roster: every call says so.
func NewRoster(home string) *Roster {
	r := &Roster{Home: home, Store: protected.New(home)}
	switch d, err := store.SharedIfThere(paths.DBFile(home)); {
	case err != nil:
		r.err = err
	case d == nil:
		r.err = fmt.Errorf("%s has no database", home)
	default:
		r.DB = d
	}
	return r
}

// settingKinds are the agent settings, each a column of the agents table under the same name: s text, i integer, b true or false.
var settingKinds = map[sqltext.SQL]byte{
	"vendor": 's', "model": 's', "effort": 's', "mode": 's', "enabled": 'b', "context_tokens": 'i',
	"sandbox": 'b', "sandbox_allow": 's', "chrome": 'b',
	"mcp_config": 's', "schedules": 's', "account": 's',
	"session_mode":        's',
	"compact_at_task_end": 'b',
	"look":                's',
}

// seatOwn are the settings a temp keeps on its own row: its look, which the daemon matches to its agent's (AssignLooks), and its
// schedules, which it never has, since its agent's would run twice. Every other setting of a temp but toolOwn is its agent's, read and
// written on the agent's row, so a change to the agent reaches the temp's next session.
var seatOwn = []string{"look", "schedules"}

// toolOwn are the settings a temp holds of its own once one of them is set on it: its tool, model and effort, which go together. A temp's
// vendor column set is the sign: then all three are read from its row, else from its agent's. A temp reused for a new task starts on its
// agent's again (ClearToolOwn).
var toolOwn = []string{"vendor", "model", "effort"}

// settingsID is the id of the row that holds the settings of the agent of row id: the agent a seat (a temp or a person's seat) is of, else
// id itself.
func settingsID(q db.Q, id int64) (int64, error) {
	from, err := paths.SeatOf(q, actor.Key(actor.Agent, id))
	if err != nil || from == "" {
		return id, err
	}
	_, of, ok := actor.Parse(from)
	if !ok {
		return 0, fmt.Errorf("%s is not an agent's key", from)
	}
	return of, nil
}

// settingKeys is settingKinds' keys in order, for the SELECT.
var settingKeys = func() []sqltext.SQL {
	out := make([]sqltext.SQL, 0, len(settingKinds))
	for k := range settingKinds {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}()

// settingColumn is the column of the agents table that setting name is, the program's own text, or false when name is no setting: a name
// from outside reaches a query only through here.
func settingColumn(name string) (sqltext.SQL, bool) {
	for key := range settingKinds {
		if string(key) == name {
			return key, true
		}
	}
	return "", false
}

// NotRegistered is the error for a name no agent row has.
type NotRegistered struct{ Name string }

func (e *NotRegistered) Error() string { return fmt.Sprintf("agent '%s' is not registered", e.Name) }

// IsRefusal is whether err is a Roster's answer to the caller (a refused value or name, a missing agent), not a failure.
func IsRefusal(err error) bool {
	var r *names.Refusal
	var n *NotRegistered
	return errors.As(err, &r) || errors.As(err, &n)
}

func refuse(format string, a ...any) error { return &names.Refusal{Msg: fmt.Sprintf(format, a...)} }

// row is where an agent is: its id (0 when there is none yet), its workspace's id (0 when there is none), name and default folder, and
// own, the folder of its workspace it works in ("" for the default).
type row struct {
	id, ws                    int64
	wsName, name, folder, own string // name: a new agent's, from "workspace/name"
	lead                      bool
}

// works is the folder the agent works in: its own, else its workspace's default.
func (r row) works() string {
	if r.own != "" {
		return r.own
	}
	return r.folder
}

// find is where who's agent is: who is its key, "workspace/name" (of an agent that may not be there yet: a new one's workspace and
// name), or any other word paths.AgentKeyIn takes.
func find(q db.Q, who string) (row, error) {
	wsName, agent, qualified := strings.Cut(who, "/")
	if !qualified {
		k, err := paths.AgentKeyIn(q, who)
		if err != nil || k == "" {
			return row{}, err
		}
		_, id, _ := actor.Parse(k)
		var r row
		var lead sql.NullInt64
		err = q.QueryRow(`SELECT a.id, w.id, w.name, w.folder, COALESCE(a.folder, ''), w.lead FROM agents a JOIN workspaces w ON w.id = a.workspace
			WHERE a.id = ?`, id).Scan(&r.id, &r.ws, &r.wsName, &r.folder, &r.own, &lead)
		r.lead = lead.Valid && lead.Int64 == r.id
		return r, err
	}
	r := row{wsName: wsName, name: agent}
	var lead sql.NullInt64
	err := q.QueryRow("SELECT id, folder, lead FROM workspaces WHERE name = ?", wsName).Scan(&r.ws, &r.folder, &lead)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	err = q.QueryRow("SELECT id, COALESCE(folder, '') FROM agents WHERE workspace = ? AND name = ?", r.ws, agent).Scan(&r.id, &r.own)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	r.lead = lead.Valid && lead.Int64 == r.id
	return r, err
}

// Model is the model the agent runs, its vendor's default when none is set; "" for an agent not registered.
func (r *Roster) Model(name string) (string, error) {
	cfg, err := r.Read(name)
	if _, ok := errors.AsType[*NotRegistered](err); ok {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	_, model, _ := Parts(cfg)
	return model, nil
}

// Read is the agent's settings: a key only when its column is set, repo the folder of its workspace it works in.
func (r *Roster) Read(name string) (Config, error) {
	if r.memo == nil {
		return r.read(name)
	}
	got, ok := r.memo[name]
	if !ok {
		got.cfg, got.err = r.read(name)
		r.memo[name] = got
	}
	return maps.Clone(got.cfg), got.err
}

func (r *Roster) read(name string) (Config, error) {
	if r.err != nil {
		return nil, r.err
	}
	at, err := find(r.DB, name)
	if err != nil {
		return nil, err
	}
	if at.id == 0 {
		return nil, &NotRegistered{name}
	}
	from, err := settingsID(r.DB, at.id)
	if err != nil {
		return nil, err
	}
	vals := make([]any, len(settingKeys))
	cols := make([]sqltext.SQL, len(settingKeys))
	for i, k := range settingKeys {
		vals[i] = new(any)
		cols[i] = "s." + k
		if slices.Contains(seatOwn, string(k)) {
			cols[i] = "a." + k
		}
		if slices.Contains(toolOwn, string(k)) {
			cols[i] = "CASE WHEN a.vendor IS NOT NULL AND " + TempSQL("a") + " THEN a." + k + " ELSE s." + k + " END"
		}
	}
	if err := r.DB.QueryRow(string("SELECT "+sqltext.Join(cols, ", ")+" FROM agents a JOIN agents s ON s.id = ? WHERE a.id = ?"), from, at.id).
		Scan(vals...); err != nil {
		return nil, err
	}
	cfg := Config{"name": name}
	if f := at.works(); f != "" {
		cfg["repo"] = f
	}
	for i, k := range settingKeys {
		v := *(vals[i].(*any))
		if v == nil {
			continue
		}
		if settingKinds[k] == 'b' {
			n, _ := v.(int64)
			v = n != 0
		}
		cfg[string(k)] = v
	}
	if from != at.id {
		if err := dropOthersPin(r.DB, at.id, cfg); err != nil {
			return nil, err
		}
		r.dropOtherToolPin(cfg)
	}
	return cfg, nil
}

// dropOtherToolPin leaves out of a seat's settings cfg its agent's pin when the pin is an account of another tool than the seat's own: a
// temp set to the other tool is placed among that tool's accounts.
func (r *Roster) dropOtherToolPin(cfg Config) {
	pin, _ := cfg["account"].(string)
	if pin == "" || r.Home == "" {
		return
	}
	pin = strings.TrimSpace(pin)
	if _, err := os.Stat(paths.AccountDir(r.Home, pin)); err != nil {
		return // an account this home has no folder for says nothing of its tool
	}
	if vendor, _, _ := Parts(cfg); AccountVendor(r.Home, pin) != vendor {
		delete(cfg, "account")
	}
}

// dropOthersPin leaves out of the settings cfg of a person's seat (row id) its agent's pin when it names an account its person did not add:
// a seat runs on its own person's accounts only, so it is placed among them.
func dropOthersPin(q db.Q, id int64, cfg Config) error {
	pin, _ := cfg["account"].(string)
	if pin == "" {
		return nil
	}
	_, person, err := paths.PersonSeat(q, actor.Key(actor.Agent, id))
	if err != nil || person == "" {
		return err
	}
	mine, err := AccountsOf(q, person)
	if err != nil {
		return err
	}
	if !mine[strings.TrimSpace(pin)] {
		delete(cfg, "account")
	}
	return nil
}

// SetKeys sets settings of the agent (a nil value goes back to the default). repo is the folder it works in (setFolder). The founder's
// session only.
func (r *Roster) SetKeys(name string, set []yamlcompat.Pair) error {
	if err := requireFounder(); err != nil {
		return err
	}
	if r.err != nil {
		return r.err
	}
	at, err := find(r.DB, name)
	if err != nil {
		return err
	}
	if at.id == 0 {
		return &NotRegistered{name}
	}
	return inTx(r.DB, func(q db.Q) error { return r.set(q, at, set) })
}

func (r *Roster) set(q db.Q, at row, set []yamlcompat.Pair) error {
	for _, kv := range set {
		if kv.Key == "repo" {
			folder, _ := kv.Val.(string)
			if err := setFolder(q, at, folder); err != nil {
				return err
			}
			continue
		}
		settingCol, ok := settingColumn(kv.Key)
		if !ok {
			return refuse("%s is not an agent setting", kv.Key)
		}
		val := kv.Val
		if val == nil && kv.Key == "enabled" { // the one NOT NULL setting: its default is on
			val = true
		}
		v, err := column(kv.Key, settingKinds[settingCol], val)
		if err != nil {
			return err
		}
		id := at.id
		own, err := toolOwnOf(q, at.id, kv.Key)
		if err != nil {
			return err
		}
		if own && kv.Key == "vendor" && v == nil { // the column keeps the default tool as none; set, it marks the three as the temp's own
			v = DefaultVendor
		}
		if !own && !slices.Contains(seatOwn, kv.Key) {
			if id, err = settingsID(q, at.id); err != nil {
				return err
			}
		}
		// kv.Key is one of settingKinds', never input text.
		if _, err := q.Exec(string("UPDATE agents SET "+settingCol+" = ? WHERE id = ?"), v, id); err != nil {
			return err
		}
	}
	return nil
}

// toolOwnOf is whether key is written on row id's own row as one of toolOwn: id is a temp and key is its tool, model or effort. The first
// such write copies its agent's three onto it, so the two it does not name stay as they were.
func toolOwnOf(q db.Q, id int64, key string) (bool, error) {
	if !slices.Contains(toolOwn, key) {
		return false, nil
	}
	var vendor sql.NullString
	if err := q.QueryRow(string("SELECT vendor FROM agents a WHERE id = ? AND "+TempSQL("a")), id).Scan(&vendor); errors.Is(err, sql.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	if vendor.Valid {
		return true, nil
	}
	of, err := settingsID(q, id)
	if err != nil {
		return false, err
	}
	_, err = q.Exec(`UPDATE agents SET vendor = (SELECT COALESCE(s.vendor, ?) FROM agents s WHERE s.id = ?),
		model = (SELECT s.model FROM agents s WHERE s.id = ?), effort = (SELECT s.effort FROM agents s WHERE s.id = ?) WHERE id = ?`,
		DefaultVendor, of, of, of, id)
	return true, err
}

// SettingTarget is the target whose row keeps key at scope and target: a seat's setting is its agent's but seatOwn, and toolOwn while
// the temp holds them of its own; a seat's repo is its own folder (setFolder).
func SettingTarget(q db.Q, scope, target, key string) (string, error) {
	if scope != envAgent || key == "repo" || slices.Contains(seatOwn, key) {
		return target, nil
	}
	if slices.Contains(toolOwn, key) {
		kind, id, ok := actor.Parse(target)
		if !ok || kind != actor.Agent {
			return target, nil
		}
		var own bool
		err := q.QueryRow(string("SELECT vendor IS NOT NULL FROM agents a WHERE id = ? AND "+TempSQL("a")), id).Scan(&own)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
		if own {
			return target, nil
		}
	}
	return paths.KnowsAs(q, target)
}

// isTemp is whether agent is a temp (a helper of an agent), whose tool, model and effort may be its own.
func (r *Roster) isTemp(agent string) (bool, error) {
	at, err := find(r.DB, agent)
	if err != nil {
		return false, err
	}
	var one int
	err = r.DB.QueryRow(string("SELECT 1 FROM agents a WHERE a.id = ? AND "+TempSQL("a")), at.id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return err == nil, err
}

// SettingsApplied, with an agent after it, is the meta key of the launch flags the agent was last restarted for (tick.ApplySettings).
const SettingsApplied = "settings_applied:"

// ClearToolOwn has temp seat (its key) follow its agent's tool, model and effort again, forgetting who set its own: a seat reused for a new task starts on its agent's
// current settings. had says it held its own; then the flags it was last restarted for go too, so the same model set on it again restarts it.
func ClearToolOwn(q db.Q, seat string) (had bool, err error) {
	_, id, ok := actor.Parse(seat)
	if !ok {
		return false, fmt.Errorf("%s is not an agent's key", seat)
	}
	r, err := q.Exec(string("UPDATE agents SET vendor = NULL, model = NULL, effort = NULL WHERE id = ? AND vendor IS NOT NULL AND "+TempSQL("agents")), id)
	if err != nil {
		return false, err
	}
	if n, err := r.RowsAffected(); err != nil || n == 0 {
		return false, err
	}
	// Its next own values are copied from its agent's: whoever set its last ones did not set those.
	if err := db.ForgetSettingChanges(q, envAgent, seat, toolOwn...); err != nil {
		return false, err
	}
	return true, db.ClearMeta(q, SettingsApplied+seat)
}

// column is v as the column of kind holds it; nil stays nil (the default).
func column(key string, kind byte, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch x := v.(type) {
	case string:
		if kind == 's' {
			return x, nil
		}
	case bool:
		if kind == 'b' {
			if x {
				return 1, nil
			}
			return 0, nil
		}
	case int64:
		if kind == 'i' {
			return x, nil
		}
	case int:
		if kind == 'i' {
			return int64(x), nil
		}
	}
	return nil, refuse("%s cannot be %v", key, v)
}

// OtherFolders are the folders of this agent's workspace it does not work in, which its session gets beside its own.
func (r *Roster) OtherFolders(name string) []string {
	if r.err != nil {
		return nil
	}
	at, err := find(r.DB, name)
	if err != nil || at.id == 0 {
		return nil
	}
	fs, _ := Folders(r.DB, at.ws) // unreadable, it reads none
	var out []string
	for _, f := range fs {
		if real(f) != real(at.works()) {
			out = append(out, f)
		}
	}
	return out
}

// OtherDesks are its OtherFolders as its session gets them: each as the agent's own desk there when the worktree pool gave it one,
// else the folder itself (a plain folder, or a desk not made yet). A folder gone says is not there is left out; nil leaves none out.
func (r *Roster) OtherDesks(name string, gone func(folder string) bool) []string {
	var out []string
	for _, f := range r.OtherFolders(name) {
		if gone != nil && gone(f) {
			continue
		}
		if d := DeskIn(r.DB, name, f); d != "" {
			f = d
		}
		out = append(out, f)
	}
	return out
}

// DeskIn is the desk agent holds in the repository at folder, "" for none: the one recorded first, as the pool takes it.
func DeskIn(q db.Q, agent, folder string) string {
	var path string
	if err := q.QueryRow("SELECT path FROM worktree_folders WHERE holder = ? AND repo = ? ORDER BY last_used, path LIMIT 1",
		agent, real(folder)).Scan(&path); err != nil {
		return ""
	}
	return path
}

// Repos are the folders of its workspace a commit or branch of this agent's task is looked for in: its own first, then the others.
func (r *Roster) Repos(name string) []string {
	var out []string
	if own := r.RepoOf(name); own != "" {
		out = append(out, own)
	}
	return append(out, r.OtherFolders(name)...)
}

// RepoOf is the folder of its workspace this agent works in; "" when it has none.
func (r *Roster) RepoOf(name string) string {
	repo, _ := r.ReadRepo(name)
	return repo
}

// ReadRepo is RepoOf with the error of a roster that could not be read, so a caller can tell "no repo" from "not known".
func (r *Roster) ReadRepo(name string) (string, error) {
	if r.err != nil {
		return "", r.err
	}
	at, err := find(r.DB, name)
	if err != nil || at.id == 0 {
		return "", err
	}
	return at.works(), nil
}

// RegisterOpts is what Register is asked to set; a nil field is left as it is.
type RegisterOpts struct {
	Role, Repo string
	// By and Approver are who asked for the agent and who OK'd it, kept on its first role and standing context; By "" is Handline.
	By, Approver                           string
	Model, Effort, Vendor, Mode, MCPConfig *string
	// Account pins the agent to that account (PinFor); "" takes its pin away.
	Account         *string
	ContextTokens   *int64
	Chrome, Sandbox *bool
	// SandboxAllow is sandbox_allow's entries, one per line; "" clears it.
	SandboxAllow *string
	// SessionMode is how its sessions run (SessionModes); "" follows its workspace.
	SessionMode *string
	// Machine is the node a new workspace is made on, "" for this one; Repo on another is resolved there already.
	Machine string
	// Owner is the person a new agent is kept for, "" for the install's owner: it runs only on accounts they added.
	Owner string
	// Template and Job are the keys of the team template and the job an agent is hired from, kept on a new agent; "" for none.
	Template, Job string
}

func strp(s string) *string { return &s }

func present(p *string) bool { return p != nil && *p != "" }

// Register creates or updates an agent: its row (and its workspace's, for a new workspace), its folders and its role. A new agent is
// named workspace/name; a new workspace's first agent leads it. An agent there is may be named by any word paths.AgentKeyIn takes.
func (r *Roster) Register(name string, o RegisterOpts) (string, error) {
	if present(o.Vendor) {
		if err := CheckVendor(*o.Vendor); err != nil {
			return "", err
		}
	}
	if o.Mode != nil && !contains(Modes, *o.Mode) {
		return "", refuse("mode must be one of %s, not %s", strings.Join(Modes, ", "), quote(*o.Mode))
	}
	var mcp string
	if present(o.MCPConfig) {
		var err error
		if mcp, err = MCPConfigText(*o.MCPConfig); err != nil {
			return "", err
		}
	}
	// First, so an agent's refusal leaves nothing written: the grant is the founder's alone.
	if err := requireFounder(); err != nil {
		return "", err
	}
	if r.err != nil {
		return "", r.err
	}
	var made int64
	if err := inTx(r.DB, func(q db.Q) error {
		var err error
		made, err = r.register(q, name, o, mcp)
		return err
	}); err != nil {
		return "", err
	}
	d, err := r.folders(name, o)
	if err != nil || made == 0 {
		return d, err
	}
	return d, seedWorkspace(r.DB, actor.Key(actor.Workspace, made), time.Now().Unix())
}

// register is Register's rows, in one transaction with the name checks. made is the id of the workspace it made, 0 when it made none.
func (r *Roster) register(q db.Q, name string, o RegisterOpts, mcp string) (made int64, err error) {
	at, err := find(q, name)
	if err != nil {
		return 0, err
	}
	now := time.Now().Unix()
	owner := o.Owner
	if owner == "" {
		if owner, err = actor.Owner(q); err != nil {
			return 0, err
		}
	}
	repo := expandUser(o.Repo)
	if at.id == 0 && at.name == "" {
		return 0, refuse("a new agent is named as workspace/name, not %s", name)
	}
	if at.ws == 0 {
		self := joined.NodeIDOf(r.Home)
		machine, local := o.Machine, o.Machine == "" || o.Machine == self
		if local {
			machine = self
		}
		if at.ws, at.folder, err = createWorkspace(q, at.wsName, repo, machine, local); err != nil {
			return 0, err
		}
		made = at.ws
		repo = at.folder // resolved: set finds it unchanged
	}
	if o.Mode != nil {
		held, err := HeldFor(q, at.ws)
		if err != nil {
			return 0, err
		}
		if said := held.ModeRefusal(*o.Mode); said != "" {
			return 0, refuse("%s", said)
		}
	}
	isNew := at.id == 0
	if isNew {
		agent := at.name
		var lead sql.NullInt64
		if err := q.QueryRow("SELECT lead FROM workspaces WHERE id = ?", at.ws).Scan(&lead); err != nil {
			return 0, err
		}
		isLead := !lead.Valid // a new workspace's first agent leads it
		if err := names.Check(q, names.Agent, agent, at.ws); err != nil {
			return 0, err
		}
		vendor := DefaultVendor
		if present(o.Vendor) {
			vendor = *o.Vendor
		}
		model, effort := NewAgentDefaults(r.Home, vendor)
		res, err := q.Exec(`INSERT INTO agents(workspace, name, owner, model, effort, template, job, created_at)
			VALUES(?, ?, ?, ?, ?, ?, ?, ?)`, at.ws, agent, owner, nilIf(model, ""), effort, nilIf(o.Template, ""), nilIf(o.Job, ""), now)
		if err != nil {
			return 0, err
		}
		if at.id, err = res.LastInsertId(); err != nil {
			return 0, err
		}
		if isLead {
			if _, err := q.Exec("UPDATE workspaces SET lead = ? WHERE id = ?", at.id, at.ws); err != nil {
				return 0, err
			}
			at.lead = true
		}
		if err := AssignLooks(q); err != nil {
			return 0, err
		}
	}
	var set []yamlcompat.Pair
	add := func(k string, v any) { set = append(set, yamlcompat.Pair{Key: k, Val: v}) }
	if present(o.Model) {
		add("model", *o.Model)
	}
	if present(o.Effort) {
		add("effort", *o.Effort)
	}
	if repo != "" {
		add("repo", repo)
	}
	if o.ContextTokens != nil && *o.ContextTokens != 0 {
		add("context_tokens", *o.ContextTokens)
	}
	if o.Mode != nil {
		add("mode", nilIf(*o.Mode, DefaultMode))
	}
	if o.Sandbox != nil { // said either way: a NULL follows the founder's default
		add("sandbox", *o.Sandbox)
	}
	if o.SandboxAllow != nil {
		add("sandbox_allow", nilIf(*o.SandboxAllow, ""))
	}
	if o.SessionMode != nil {
		add("session_mode", nilIf(*o.SessionMode, ""))
	}
	if o.Chrome != nil {
		add("chrome", nilIfFalse(*o.Chrome))
	}
	if o.MCPConfig != nil {
		add("mcp_config", nilIf(mcp, ""))
	}
	if present(o.Vendor) {
		add("vendor", nilIf(*o.Vendor, DefaultVendor))
	}
	if o.Account != nil {
		add("account", nilIf(*o.Account, ""))
	}
	return made, r.set(q, at, set)
}

func nilIf(s, def string) any {
	if s == def {
		return nil
	}
	return s
}

func nilIfFalse(b bool) any {
	if !b {
		return nil
	}
	return true
}

// folders makes the agent's folders and, when it has none, its role and standing context. Its key is read through r.DB, which may be the
// transaction that made its row.
func (r *Roster) folders(name string, o RegisterOpts) (string, error) {
	key, err := paths.AgentKeyIn(r.DB, name)
	if err != nil {
		return "", err
	}
	if key == "" {
		return "", &NotRegistered{name}
	}
	d := paths.AgentDir(r.Home, key)
	for _, sub := range []string{"inbox", "memory"} {
		if err := os.MkdirAll(filepath.Join(d, sub), 0o755); err != nil {
			return "", err
		}
	}
	role := o.Role
	if role == "" {
		role = "(describe the role)"
	}
	role = "# " + name + "\n\n" + role
	by := o.By
	if by == "" {
		by = SeedActor
	}
	now := time.Now().Unix()
	for _, p := range [][2]string{{db.PartRole, role}, {db.PartBase, "# base - " + name + "\n\n(injected into every session, so it is fixed overhead.)"}} {
		was, err := db.CurrentInstruction(r.DB, key, p[0])
		if err != nil {
			return "", err
		}
		if was != nil {
			continue // an agent made again keeps what it has
		}
		if _, err := db.SetInstruction(r.DB, key, p[0], p[1], by, o.Approver, now); err != nil {
			return "", err
		}
	}
	return d, nil
}

// inTx runs f in a transaction of q, or on q itself when q is one already.
func inTx(q db.Q, f func(db.Q) error) error {
	b, ok := q.(interface{ Begin() (*sql.Tx, error) })
	if !ok {
		return f(q)
	}
	tx, err := b.Begin()
	if err != nil {
		return err
	}
	if err := f(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// NewRosterOn is the roster of home on q: the transaction a write is part of.
func NewRosterOn(q db.Q, home string) *Roster {
	return &Roster{DB: q, Home: home, Store: protected.New(home)}
}

// Remove deletes the agent's row and takes it out of the rules that name it. When it leads a workspace others are still in, the oldest of
// them (NextLead) leads it from then on; the workspace goes with its last agent.
func (r *Roster) Remove(name string) error {
	if r.err != nil {
		return r.err
	}
	return inTx(r.DB, func(q db.Q) error {
		at, err := find(q, name)
		if err != nil {
			return err
		}
		if at.id == 0 {
			return &NotRegistered{name}
		}
		var others int
		if err := q.QueryRow("SELECT COUNT(*) FROM agents WHERE workspace = ? AND id != ?", at.ws, at.id).Scan(&others); err != nil {
			return err
		}
		if at.lead {
			next, err := NextLead(q, at.ws)
			if err != nil {
				return err
			}
			var lead any // NULL for the last agent, whose workspace goes below
			if next != "" {
				_, id, _ := actor.Parse(next)
				lead = id
			}
			if _, err := q.Exec("UPDATE workspaces SET lead = ? WHERE id = ?", lead, at.ws); err != nil {
				return err
			}
		}
		if _, err := q.Exec("DELETE FROM agents WHERE id = ?", at.id); err != nil {
			return err
		}
		if err := dropEmptyGroups(q, at.ws); err != nil {
			return err
		}
		if err := dropFromRules(q, actor.Key(actor.Agent, at.id)); err != nil {
			return err
		}
		if others == 0 {
			if err := ClearWorkspace(q, at.ws); err != nil {
				return err
			}
			_, err = q.Exec("DELETE FROM workspaces WHERE id = ?", at.ws)
		}
		return err
	})
}

// NextLead is the key of the agent that leads workspace ws (its id) once its lead leaves: the oldest other agent in it (the lowest id),
// never a seat (a temp lent from an agent), "" when there is none.
func NextLead(q db.Q, ws int64) (string, error) {
	var id sql.NullInt64
	err := q.QueryRow(`SELECT MIN(a.id) FROM agents a JOIN workspaces w ON w.id = a.workspace
		WHERE a.workspace = ? AND a.hired_from IS NULL AND (w.lead IS NULL OR a.id != w.lead)`, ws).Scan(&id)
	if err != nil || !id.Valid {
		return "", err
	}
	return actor.Key(actor.Agent, id.Int64), nil
}

// Rename gives the agent old the name new in its workspace. A lead is renamed like any agent: its workspace keeps its name.
func (r *Roster) Rename(old, new string) error {
	if r.err != nil {
		return r.err
	}
	return inTx(r.DB, func(q db.Q) error {
		at, err := find(q, old)
		if err != nil {
			return err
		}
		if at.id == 0 {
			return &NotRegistered{old}
		}
		if err := names.Check(q, names.Agent, new, at.ws); err != nil {
			return err
		}
		_, err = q.Exec("UPDATE agents SET name = ? WHERE id = ?", new, at.id)
		return err
	})
}

// requireFounder is an error when the caller is an agent's session: the roster is the founder's to change.
func requireFounder() error {
	if protected.InAgentSession() {
		return protected.ErrNotTheFounder
	}
	return nil
}
