package team

import (
	"database/sql"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// newHome is a home as the daemon's first start leaves it: a database with the owner, p1, and no agents. The caller is the founder.
func newHome(t *testing.T) string {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := filepath.Join(t.TempDir(), "home")
	d, err := storetest.OpenAt(t, paths.DBFile(home))
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	t.Cleanup(func() { storetest.ForgetShared(paths.DBFile(home)) })
	return home
}

// keyer turns a word that names an agent (ws/name, ws for its lead) into its key in home; a word no agent has (human, nobody) stays as it is.
func keyer(home string) func(string) string {
	return func(n string) string {
		if k := paths.AgentKey(home, n); k != "" {
			return k
		}
		return n
	}
}

// register registers each of names: ws/agent, or a bare ws for that workspace's lead (named lead).
func register(t *testing.T, r *Roster, names ...string) {
	t.Helper()
	for _, n := range names {
		if !strings.Contains(n, "/") {
			n += "/lead"
		}
		if _, err := r.Register(n, RegisterOpts{}); err != nil {
			t.Fatalf("register %s: %v", n, err)
		}
	}
}

func TestRegisterMakesTheWorkspaceAndItsLeadAndReadsBack(t *testing.T) {
	home := newHome(t)
	if err := joined.KeepNodeID(home, "m0"); err != nil {
		t.Fatal(err)
	}
	r := NewRoster(home)
	repo := testfiles.GitCheckout(t)
	if _, err := r.Register("shop/lead", RegisterOpts{Repo: repo, Model: strp("opus")}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Register("shop/ui", RegisterOpts{Effort: strp("high"), Sandbox: new(bool)}); err != nil {
		t.Fatal(err)
	}
	d, _ := store.Shared(paths.DBFile(home))
	var ws, folder, lead, owner, machine string
	if err := d.QueryRow("SELECT w.name, w.folder, a.name, a.owner, w.machine FROM workspaces w JOIN agents a ON a.id = w.lead").
		Scan(&ws, &folder, &lead, &owner, &machine); err != nil {
		t.Fatal(err)
	}
	if ws != "shop" || folder != repo || lead != names.Lead || owner != "p1" || machine != "m0" { // on this machine, the master
		t.Fatalf("workspace %s at %s on %s led by %s, owned by %s", ws, folder, machine, lead, owner)
	}
	cfg, err := r.Read("shop/ui")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := ParseLook(lookText(cfg)); !ok { // given with its row, not at the next tick
		t.Fatalf("a new agent's look is %v", cfg["look"])
	}
	delete(cfg, "look")
	want := Config{"name": "shop/ui", "repo": repo, "model": DefaultModel, "effort": "high", "enabled": true, "sandbox": false}
	if len(cfg) != len(want) {
		t.Fatalf("%v, want %v", cfg, want)
	}
	for k, v := range want {
		if cfg[k] != v {
			t.Fatalf("%s: %v, want %v (%v)", k, cfg[k], v, cfg)
		}
	}
	if lead, _ := r.Read("shop"); lead["model"] != "opus" {
		t.Fatalf("the lead: %v", lead)
	}
	// Again: only what is asked changes.
	if _, err := r.Register("shop/ui", RegisterOpts{Model: strp("haiku")}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := r.Read("shop/ui"); cfg["model"] != "haiku" || cfg["effort"] != "high" || cfg["sandbox"] != false {
		t.Fatalf("%v", cfg)
	}
	tm, _ := LoadTeam(home)
	k := keyer(home)
	if tm.ContactOf("shop") != k("shop") || tm.TeamOf(k("shop/ui")) != "shop" {
		t.Fatalf("shop's contact %q, shop.ui's workspace %q", tm.ContactOf("shop"), tm.TeamOf(k("shop/ui")))
	}
	if _, err := os.Stat(filepath.Join(paths.AgentDir(home, "shop/ui"), "memory")); err != nil {
		t.Error(err)
	}
	for _, part := range []string{db.PartRole, db.PartBase} {
		if in, err := db.CurrentInstruction(r.DB, k("shop/ui"), part); err != nil || in == nil || in.Actor != SeedActor {
			t.Errorf("%s: %+v %v", part, in, err)
		}
	}
	if got := paths.ListAgents(home); strings.Join(got, ",") != k("shop")+","+k("shop/ui") {
		t.Fatalf("listed %v", got)
	}
}

func TestOnlyTheLeadMovesTheWorkspaceFolder(t *testing.T) {
	r := NewRoster(newHome(t))
	one, two := testfiles.GitCheckout(t), testfiles.GitCheckout(t)
	register(t, r, "shop", "shop/ui")
	if _, err := r.Register("shop/ui", RegisterOpts{Repo: one}); err != nil {
		t.Fatalf("a workspace with no folder yet takes one from any agent: %v", err)
	}
	if _, err := r.Register("shop/ui", RegisterOpts{Repo: two}); err == nil || !strings.Contains(err.Error(), "set the default on its lead") {
		t.Fatalf("%v", err)
	}
	if _, err := r.Register("shop/lead", RegisterOpts{Repo: two}); err != nil {
		t.Fatal(err)
	}
	if r.RepoOf("shop/ui") != two {
		t.Fatalf("%q", r.RepoOf("shop/ui"))
	}
}

func TestRegisterRefusesWhatTheNameRulesRefuse(t *testing.T) {
	r := NewRoster(newHome(t))
	register(t, r, "shop", "shop/ui")
	for _, c := range []struct{ name, why string }{
		{"human/lead", "reserved"}, {"gate/lead", "reserved"}, {"Shop2/lead", "lowercase"}, {"shop/a.b", "lowercase"}, {"blog/ui", ""},
		{"ui/lead", "an agent"}, {"blog/shop", "a workspace"},
	} {
		_, err := r.Register(c.name, RegisterOpts{})
		var ref *names.Refusal
		if c.why == "" && err != nil || c.why != "" && (!errors.As(err, &ref) || !strings.Contains(err.Error(), c.why)) {
			t.Errorf("%s: %v, want %q", c.name, err, c.why)
		}
	}
}

func TestOnlyTheFoundersSessionRegisters(t *testing.T) {
	r := NewRoster(newHome(t))
	t.Setenv("HANDLINE_AGENT", "worker")
	if _, err := r.Register("evil/lead", RegisterOpts{}); err == nil {
		t.Fatal("an agent registered")
	}
	if len(paths.ListAgents(r.Home)) != 0 {
		t.Fatal("a refusal left a row behind")
	}
	t.Setenv("HANDLINE_AGENT", "")
	if _, err := r.Register("worker/lead", RegisterOpts{Mode: strp("bypass")}); err == nil || !strings.Contains(err.Error(), "mode must be one of") {
		t.Fatalf("bypass was taken as a mode: %v", err)
	}
	register(t, r, "worker")
	t.Setenv("HANDLINE_AGENT", "worker")
	if err := r.SetKeys("worker", nil); err == nil {
		t.Fatal("an agent set its own settings")
	}
}

func TestRouteFollowsWorkspaces(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "shop", "shop/ui", "shop/api", "blog", "blog/writer")
	d, err := store.Shared(paths.DBFile(home))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec("INSERT INTO people(id, display_name, role, created_at, removed_at) VALUES(2, 'Mia', 'member', 0, NULL), (3, 'Gone', 'member', 0, 1)"); err != nil {
		t.Fatal(err)
	}
	tm, err := LoadTeam(home)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		from, to string
		depth    int
		ok       bool
		why      string
	}{
		{"shop/ui", "shop/api", 0, true, "are in workspace shop"},
		{"shop/ui", "shop", 0, true, "are in workspace shop"},
		{"shop", "shop/ui", 0, true, ""},
		{"shop/ui", "blog", 0, true, "leads workspace blog"},
		{"shop/ui", "blog/writer", 0, false, "another workspace"},
		{"shop/ui", actor.OwnerKey, 0, true, "may ask a person"},
		{actor.OwnerKey, "blog/writer", 0, true, "a person reaches anyone"},
		{"shop/ui", "p2", 0, true, "may ask a person"},
		{"p2", "blog/writer", 0, true, "a person reaches anyone"},
		{"shop/ui", "p3", 0, false, "unknown target"},
		{"shop/ui", "shop/ui", 0, false, "cannot ask itself"},
		{"shop/ui", "nobody", 0, false, "unknown target"},
		{"shop/ui", "shop/api", DefaultMaxChainDepth, false, "chain depth"},
	} {
		d := tm.Route(keyer(home)(c.from), keyer(home)(c.to), c.depth)
		if d.Allowed != c.ok || !strings.Contains(d.Reason, c.why) {
			t.Errorf("%s -> %s: %v %q, want %v %q", c.from, c.to, d.Allowed, d.Reason, c.ok, c.why)
		}
	}
}

// Agents are peers: no row says whom an agent reports to.
func TestAgentsHaveNoReportsToColumn(t *testing.T) {
	home := newHome(t)
	register(t, NewRoster(home), "web", "web/dev")
	d, _ := store.Shared(paths.DBFile(home))
	var n int
	if err := d.QueryRow("SELECT COUNT(*) FROM pragma_table_info('agents') WHERE name = 'reports_to'").Scan(&n); err != nil || n != 0 {
		t.Fatalf("reports_to columns %d, %v", n, err)
	}
}

func TestContactAndRoleOfAnAgent(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "web", "web/dev", "web/auditor", "ops", "ops/dev")
	d, _ := store.Shared(paths.DBFile(home))
	d.Exec("UPDATE agents SET role = 'check' WHERE name = 'auditor'")
	tm, _ := LoadTeam(home)
	k := keyer(home)
	for _, c := range []struct{ agent, role string }{{"web/dev", RoleWork}, {"web/auditor", RoleCheck}, {"web", RoleWork}} {
		if ro := tm.TaskRole(k(c.agent)); ro != c.role {
			t.Errorf("%s: role %s, want %s", c.agent, ro, c.role)
		}
	}
	if tm.ContactOf("web") != k("web") || tm.ContactOf("ops") != k("ops") || tm.ContactOf("none") != "" {
		t.Error("contacts")
	}
	if tm.TeamOf(k("ops/dev")) != "ops" || strings.Join(tm.Members("ops"), ",") != k("ops")+","+k("ops/dev") {
		t.Error("workspace or members")
	}
	var none *Team
	if none.ContactOf("web") != "" || none.TaskRole("web/auditor") != RoleWork {
		t.Error("no team: no contact, work")
	}
	empty, err := LoadTeam(t.TempDir())
	if err != nil || len(empty.Agents) != 0 || len(paths.ListAgents(t.TempDir())) != 0 {
		t.Fatalf("a home with no database has no agents: %v", err)
	}
}

func TestRemoveAndRename(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop/lead")
	d0, _ := store.Shared(paths.DBFile(home))
	seat, err := NewSeat(d0, keyer(home)("shop/lead"), 1) // older than ui, but a seat never leads
	if err != nil {
		t.Fatal(err)
	}
	register(t, r, "shop/ui", "shop/api", "solo/lead")
	key := keyer(home)
	lead, ui, api, solo := key("shop/lead"), key("shop/ui"), key("shop/api"), key("solo")
	d, _ := store.Shared(paths.DBFile(home))
	ws := func() (n int64) {
		d.QueryRow("SELECT id FROM workspaces WHERE name = 'shop'").Scan(&n)
		return n
	}()
	leadOf := func() string {
		var id sql.NullInt64
		d.QueryRow("SELECT lead FROM workspaces WHERE name = 'shop'").Scan(&id)
		if !id.Valid {
			return ""
		}
		return actor.Key(actor.Agent, id.Int64)
	}
	if next, err := NextLead(d, ws); err != nil || next != ui {
		t.Fatalf("next lead %q, %v: want the oldest other agent, %s", next, err, ui)
	}
	if err := r.Rename(lead, "boss"); err != nil {
		t.Fatalf("a lead with agents renames like any agent: %v", err)
	}
	if got := leadOf(); got != lead {
		t.Fatalf("lead %s after its rename", got)
	}
	if err := r.Remove("nobody"); !IsRefusal(err) {
		t.Fatalf("a name with no row is refused, not removed: %v", err)
	}
	if IsRefusal(errors.New("disk I/O error")) {
		t.Fatal("a failure is no refusal")
	}
	for _, c := range []struct{ from, to, why string }{
		{ui, "api", "already the name"},
		{ui, "shop", "a workspace"},
		{ui, "a.b", "is not a"},
	} {
		if err := r.Rename(c.from, c.to); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s -> %s: %v, want %q", c.from, c.to, err, c.why)
		}
	}
	if _, err := r.Register("nowhere", RegisterOpts{}); err == nil || !IsRefusal(err) {
		t.Fatalf("a new agent is named as workspace/name: %v", err)
	}
	if err := r.Remove(lead); err != nil {
		t.Fatalf("a lead with agents goes: %v", err)
	}
	if got := leadOf(); got != ui {
		t.Fatalf("lead %s after the lead left, want the oldest other agent %s", got, ui)
	}
	if err := r.Remove(api); err != nil {
		t.Fatal(err)
	}
	if next, _ := NextLead(d, ws); next != "" {
		t.Fatalf("next lead %q of a workspace of one", next)
	}
	for _, k := range []string{seat, ui} { // agent.retire takes a lead's idle seats with it
		if err := r.Remove(k); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(paths.ListAgents(home), ","); got != solo {
		t.Fatalf("left %s", got)
	}
	var n int
	d.QueryRow("SELECT COUNT(*) FROM workspaces").Scan(&n)
	if n != 1 {
		t.Fatalf("%d workspaces: the last agent's goes with it", n)
	}
}

// accountDir gives the account named name a row in home's database, when it has none, and is its folder, which the caller makes.
func accountDir(t *testing.T, home, name string) string {
	t.Helper()
	d, err := storetest.OpenAt(t, paths.DBFile(home))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	if _, err := d.Exec("INSERT INTO accounts(name, owner, created_at) VALUES(?, 'p1', 0) ON CONFLICT(name) DO NOTHING", name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { storetest.ForgetShared(paths.DBFile(home)) })
	return paths.AccountDir(home, name)
}

func TestARosterOfAHomeWithNoDatabaseMakesNone(t *testing.T) {
	home := filepath.Join(t.TempDir(), "home")
	if _, err := NewRoster(home).Read("shop"); err == nil {
		t.Fatal("read a roster with no database")
	}
	if _, err := os.Stat(paths.DBFile(home)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a database was made: %v", err)
	}
}

func TestTheRosterFindsAnAgentByItsKey(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop", "shop/ui")
	ui := keyer(home)("shop/ui")
	if err := r.SetKeys(ui, []yamlcompat.Pair{{Key: "model", Val: "opus"}}); err != nil {
		t.Fatal(err)
	}
	if cfg, err := r.Read(ui); err != nil || cfg["model"] != "opus" {
		t.Fatalf("%v %v", cfg, err)
	}
	if _, err := r.Read("a999"); err == nil {
		t.Fatal("read a key no agent has")
	}
}

func runGit(dir string, args ...string) (string, error) {
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	return string(out), err
}

// A new agent's model and effort, when it names none, are config.yaml's default for its vendor; an existing agent keeps its own.
func TestANewAgentTakesItsVendorsDefaults(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	repo := testfiles.GitCheckout(t)
	if _, err := r.Register("shop/lead", RegisterOpts{Repo: repo}); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(paths.ConfigFile(home), []byte("default_model_claude: opus\ndefault_effort_claude: high\ndefault_model_codex: gpt-5.1-codex\n"+
		"default_effort_codex: bogus\n"), 0o644)
	if _, err := r.Register("shop/ui", RegisterOpts{}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Register("shop/cx", RegisterOpts{Vendor: strp("codex")}); err != nil {
		t.Fatal(err)
	}
	for agent, want := range map[string][2]string{"shop": {DefaultModel, DefaultEffort}, "shop/ui": {"opus", "high"},
		"shop/cx": {"gpt-5.1-codex", DefaultEffort}} {
		cfg, _ := r.Read(agent)
		if cfg["model"] != want[0] || cfg["effort"] != want[1] {
			t.Errorf("%s: %v %v, want %v", agent, cfg["model"], cfg["effort"], want)
		}
	}
	if _, err := r.Register("shop/own", RegisterOpts{Model: strp("haiku")}); err != nil {
		t.Fatal(err)
	}
	if cfg, _ := r.Read("shop/own"); cfg["model"] != "haiku" || cfg["effort"] != "high" {
		t.Errorf("a model named at register beats the default: %v", cfg)
	}
	if m, e := NewAgentDefaults(t.TempDir(), "codex"); m != "" || e != DefaultEffort {
		t.Errorf("codex unset: %q %q", m, e)
	}
}

// A temp has its agent's settings as they are now, not as they were when it was hired: a context limit or model changed on the agent
// after the temp exists is what the temp's next session reads, and a setting set through the temp is the agent's. Its look and
// schedules stay its own, and so do its tool, model and effort once set on it (TestATempsOwnModelFollowsUntilSetAndResetsOnReuse).
func TestATempReadsItsAgentsSettingsNow(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop/lead")
	lead := keyer(home)("shop/lead")
	if err := r.SetKeys(lead, []yamlcompat.Pair{{Key: "context_tokens", Val: int64(700000)}, {Key: "schedules", Val: "[]"}}); err != nil {
		t.Fatal(err)
	}
	d, _ := store.Shared(paths.DBFile(home))
	seat, err := NewSeat(d, lead, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.SetKeys(lead, []yamlcompat.Pair{{Key: "context_tokens", Val: int64(250000)}, {Key: "model", Val: "sonnet"}}); err != nil {
		t.Fatal(err)
	}
	cfg, err := r.Read(seat)
	if err != nil || ContextTokensOf(cfg) != 250000 || cfg["model"] != "sonnet" || cfg["schedules"] != nil {
		t.Fatalf("the temp reads %v %v: want its agent's context limit and model now, and no schedules", cfg, err)
	}
	if err := r.SetKeys(seat, []yamlcompat.Pair{{Key: "compact_at_task_end", Val: true}, {Key: "look", Val: "x"}}); err != nil {
		t.Fatal(err)
	}
	if of, _ := r.Read(lead); of["compact_at_task_end"] != true || of["look"] == "x" {
		t.Fatalf("the agent reads %v: a setting set through its temp is the agent's, a look the temp's own", of)
	}
	var stored sql.NullInt64
	if err := d.QueryRow("SELECT context_tokens FROM agents WHERE id = (SELECT id FROM agents WHERE hired_from = ?)", lead).Scan(&stored); err != nil || stored.Valid {
		t.Fatalf("the temp's row keeps a context limit of its own: %v %v", stored, err)
	}
}

// A temp follows its agent's tool, model and effort until one is set on it; then all three are its own, the agent's (and its pin) are
// untouched, and a later change to the agent does not reach it. Reused for a new task (ClearToolOwn) it follows its agent again.
func TestATempsOwnModelFollowsUntilSetAndResetsOnReuse(t *testing.T) {
	home := toolsHome(t)
	r := NewRoster(home)
	if _, err := r.Register("shop/lead", RegisterOpts{Model: strp("opus"), Effort: strp("high"), Account: strp("main")}); err != nil {
		t.Fatal(err)
	}
	lead := keyer(home)("shop/lead")
	d, _ := store.Shared(paths.DBFile(home))
	seat, err := NewSeat(d, lead, 1)
	if err != nil {
		t.Fatal(err)
	}
	if v, m, _ := Parts(readOK(t, r, seat)); v != DefaultVendor || m != "opus" {
		t.Fatalf("a new temp runs %s %s: want its agent's", v, m)
	}
	if why, err := r.SetField(seat, "model", "gpt-6-luna"); why != "" || err != nil {
		t.Fatalf("%q %v", why, err)
	}
	if err := r.SetKeys(lead, []yamlcompat.Pair{{Key: "effort", Val: "low"}}); err != nil {
		t.Fatal(err)
	}
	cfg := readOK(t, r, seat)
	if v, m, _ := Parts(cfg); v != "codex" || m != "gpt-6-luna" || cfg["account"] != nil {
		t.Fatalf("the temp runs %s %s on pin %v: want its own codex model, its agent's claude pin left out", v, m, cfg["account"])
	}
	cfg = readOK(t, r, lead)
	if v, m, e := Parts(cfg); v != DefaultVendor || m != "opus" || e != "low" || cfg["account"] != "main" {
		t.Fatalf("the agent runs %s %s %s on pin %v: a model set on its temp is the temp's alone", v, m, e, cfg["account"])
	}
	if why, err := r.SetField(seat, "model", "haiku"); why != "" || err != nil {
		t.Fatalf("%q %v", why, err)
	}
	if v, m, _ := Parts(readOK(t, r, seat)); v != DefaultVendor || m == "opus" {
		t.Fatalf("back on Claude Code by its own pick, the temp runs %s %s: want its own haiku", v, m)
	}
	for _, c := range [][2]string{{seat, "model"}, {seat, "effort"}, {seat, "sandbox"}, {lead, "model"}} {
		if err := db.RecordSettingChange(d, "agent", c[0], c[1], "alice", 1); err != nil {
			t.Fatal(err)
		}
	}
	if had, err := ClearToolOwn(d, seat); err != nil || !had {
		t.Fatalf("%v %v", had, err)
	}
	if _, m, _ := Parts(readOK(t, r, seat)); m != "opus" {
		t.Fatalf("the reused temp runs %s: want its agent's model now", m)
	}
	var left string
	if err := d.QueryRow("SELECT group_concat(target || ' ' || key, ', ') FROM (SELECT target, key FROM setting_changes ORDER BY target = ?, key)", lead).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if want := seat + " sandbox, " + lead + " model"; left != want {
		t.Fatalf("who set what: %q, want %q: the reused temp forgets who set its own model and effort, nothing else", left, want)
	}
	if had, _ := ClearToolOwn(d, seat); had {
		t.Fatal("a temp that follows its agent says it held its own")
	}
}

func readOK(t *testing.T, r *Roster, who string) Config {
	t.Helper()
	cfg, err := r.Read(who)
	if err != nil {
		t.Fatal(err)
	}
	return cfg
}

func TestRemovingAnAgentTakesItOutOfTheRulesThatNameIt(t *testing.T) {
	home := newHome(t)
	r := NewRoster(home)
	register(t, r, "shop/lead", "shop/one", "shop/two", "shop/check")
	key := keyer(home)
	one, two, check := key("shop/one"), key("shop/two"), key("shop/check")
	d, _ := store.Shared(paths.DBFile(home))
	ws, _, err := WorkspaceID(d, "shop")
	if err != nil {
		t.Fatal(err)
	}
	for _, rule := range []struct {
		ws    int64
		key   string
		value string
	}{{ws, RuleLandBy, one + "," + two}, {MachineRules, RuleLandBy, one}, {ws, RuleScreenCheckBy, check}, {ws, RuleLandCheck, one}} {
		if err := SetRule(d, rule.ws, rule.key, rule.value, "owner", 5); err != nil {
			t.Fatal(err)
		}
	}
	kept := func(level int64) map[string]KeptRule {
		rules, err := KeptRules(d, level)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]KeptRule{}
		for _, rule := range rules {
			out[rule.Key] = rule
		}
		return out
	}
	if err := r.Remove(one); err != nil {
		t.Fatal(err)
	}
	if got := kept(ws)[RuleLandBy]; got.Value != two || got.SetBy != "owner" || got.SetAt != 5 {
		t.Errorf("one of two landers left: %+v", got)
	}
	if got, named := kept(MachineRules)[RuleLandBy]; named {
		t.Errorf("the machine's only lander left: %+v", got)
	}
	if got := kept(ws)[RuleLandCheck].Value; got != one {
		t.Errorf("a command is no agent, whatever it reads: %v", got)
	}
	for _, who := range []string{two, check} {
		if err := r.Remove(who); err != nil {
			t.Fatal(err)
		}
	}
	for _, rule := range []string{RuleLandBy, RuleScreenCheckBy} {
		if got, named := kept(ws)[rule]; named {
			t.Errorf("the only agent of %s left: %+v", rule, got)
		}
	}
}
