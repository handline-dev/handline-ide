package adminwrites

import (
	"bufio"
	"cmp"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

type auth struct{}

func (auth) AgentOf(int) string         { return "" }
func (auth) FounderKeyOK(k string) bool { return k == "founder" }

type rig struct {
	t    *testing.T
	home string
	srv  *rpc.Server
	e    *Env
}

func newRig(t *testing.T) *rig {
	t.Helper()
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	for _, k := range []string{"HANDLINE_AGENT"} {
		t.Setenv(k, "")
	}
	home := t.TempDir()
	os.MkdirAll(teamtest.AccountDir(t, home, "main"), 0o755)
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, a := range []string{"alice", "bob"} {
		teamtest.Set(t, home, a, "vendor", "claude")
	}
	e := &Env{DB: d, Home: home, LabelKey: (&reads.Env{DB: d, Home: home}).LabelKey}
	s := rpc.NewServer(auth{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	s.DB = d
	s.Event = func(ts int64, agent, kind, payload string) error {
		_, err := db.AddEventJSON(d, ts, agent, "", kind, payload)
		return err
	}
	s.Names = teamtest.DB(t, home)
	Register(s, e)
	s.Register("config.set", rpc.Method{Role: "owner", Write: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) { // setting.set's config writes, many at once
		if a, ok := p["agent"].(string); ok {
			p["agent"] = teamtest.Key(t, home, a) // setting.set names an agent by its key
		}
		return e.SettingsSet(c, p)
	}})
	s.Register("account.set", rpc.Method{Role: "owner", Write: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) { // setting.set's account writes
		said, err := e.AccountWrite(p)
		if err != nil {
			return nil, err
		}
		return wrote(c, cmp.Or(said, "nothing changed"), nil)
	}})
	return &rig{t, home, s, e}
}

func (r *rig) one(method, params string) map[string]any {
	r.t.Helper()
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { r.srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	defer func() { cl.Close(); <-done }()
	rd := bufio.NewReader(cl)
	cl.SetDeadline(time.Now().Add(10 * time.Second))
	var m map[string]any
	for _, line := range []string{`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`,
		fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":%s}`, method, params)} {
		cl.Write([]byte(line + "\n"))
		b, err := rd.ReadBytes('\n')
		if err != nil {
			r.t.Fatal(err)
		}
		m = nil
		json.Unmarshal(b, &m)
	}
	return m
}

func (r *rig) result(m map[string]any) map[string]any {
	r.t.Helper()
	res, ok := m["result"].(map[string]any)
	if !ok {
		r.t.Fatalf("not a result: %v", m)
	}
	return res
}

func (r *rig) code(m map[string]any) string {
	r.t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		r.t.Fatalf("not an error: %v", m)
	}
	return e["data"].(map[string]any)["code"].(string)
}

func (r *rig) file(parts ...string) string {
	b, _ := os.ReadFile(filepath.Join(append([]string{r.home}, parts...)...))
	return string(b)
}

// setting is one of agent's settings as text, "" when unset.
func (r *rig) setting(agent, key string) string {
	r.t.Helper()
	cfg, err := team.NewRoster(r.home).Read(agent)
	if err != nil {
		r.t.Fatal(err)
	}
	if v, ok := cfg[key]; ok && v != nil {
		return fmt.Sprint(v)
	}
	return ""
}

// account is acct's settings in its row that are not the default, by column.
func (r *rig) account(acct string) map[string]any {
	r.t.Helper()
	rows, err := usage.ReadAccountRows(r.e.DB)
	if err != nil {
		r.t.Fatal(err)
	}
	return rows[acct]
}

func TestSettingsSetWritesEveryKeyOrNoneAndClearsOnNull(t *testing.T) {
	r := newRig(t)
	if err := os.WriteFile(filepath.Join(r.home, "config.yaml"), []byte("push_done: true\ndev_mode: true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := r.result(r.one("config.set", `{"changes":{"cost_ask_times":12,"dev_mode":null},"request_id":"t1"}`))
	if res["said"] != "cost_ask_times set, dev_mode cleared" {
		t.Fatalf("%v", res)
	}
	if got := r.file("config.yaml"); !strings.Contains(got, "push_done: true") || !strings.Contains(got, "cost_ask_times: 12") || strings.Contains(got, "dev_mode") {
		t.Fatalf("the other settings stay: %q", got)
	}
	before := r.file("config.yaml")
	if r.code(r.one("config.set", `{"changes":{"cost_ask_times":5,"keep_awake":"never"},"request_id":"t2"}`)) != "bad_request" || r.file("config.yaml") != before {
		t.Fatal("nothing is written if any key is refused")
	}
	if r.code(r.one("config.set", `{"changes":{"keep_awake":"on"},"agent":"alice","request_id":"t3"}`)) != "bad_request" {
		t.Fatal("keep_awake has no per-agent value")
	}
	r.result(r.one("config.set", `{"changes":{"cost_ask_times":60},"agent":"alice","request_id":"t4"}`))
	if r.setting("alice", "cost_ask_times") != "60" {
		t.Fatal("the agent's own setting")
	}
	r.result(r.one("config.set", `{"changes":{"account_split":"manual"},"agent":"alice","request_id":"t5"}`))
	if r.setting("alice", "account_split") != "manual" || strings.Contains(r.file("config.yaml"), "account_split") {
		t.Fatal("account_split is the agent's own, not the config's")
	}
	r.result(r.one("config.set", `{"changes":{"block_screen_capture":true},"agent":"alice","request_id":"t7"}`))
	if r.setting("alice", "block_screen_capture") != "true" || strings.Contains(r.file("config.yaml"), "block_screen_capture") {
		t.Fatal("block_screen_capture is the agent's own, not the config's")
	}
	r.result(r.one("config.set", `{"changes":{"compact_at_task_end":true},"agent":"alice","request_id":"c0"}`))
	if r.setting("alice", "compact_at_task_end") != "true" || strings.Contains(r.file("config.yaml"), "compact_at_task_end") {
		t.Fatal("compact_at_task_end is the agent's own, not the config's")
	}
	if r.code(r.one("config.set", `{"changes":{"screencapture_via_handline":true},"agent":"alice","request_id":"t8"}`)) != "bad_request" {
		t.Fatal("screencapture_via_handline has no per-agent value")
	}
	r.result(r.one("config.set", `{"changes":{"screencapture_via_handline":true},"request_id":"t9"}`))
	r.result(r.one("config.set", `{"changes":{"account_split":null},"agent":"alice","request_id":"t6"}`))
	if r.setting("alice", "account_split") != "" {
		t.Fatal("null clears the agent's own")
	}
}

// The old per-kind limits and machine load limits are unknown keys now: a shared run is what takes turns, and a machine's CPU limit holds.
func TestTheOldLeaseAndLoadLimitsAreRefused(t *testing.T) {
	r := newRig(t)
	for i, key := range []string{"heavy_max", "simulator_max", "browser_max", "host_active_cap", "load_per_core_pct", "ram_free_min_pct", "disk_free_min_gb"} {
		if r.code(r.one("config.set", `{"changes":{"`+key+`":1},"request_id":"m`+strconv.Itoa(i)+`"}`)) != "bad_request" {
			t.Fatalf("%s was taken", key)
		}
	}
}

func TestEveryPushSwitchIsAFounderFlagForTheWholeTeam(t *testing.T) {
	for _, key := range []string{"push_allow", "push_decide", "push_review", "push_done", "push_by_hand", "push_sound"} {
		r := newRig(t)
		r.result(r.one("config.set", `{"changes":{"`+key+`":false},"request_id":"p1"}`))
		if !strings.Contains(r.file("config.yaml"), key+": false") {
			t.Fatalf("%s: %q", key, r.file("config.yaml"))
		}
		if r.code(r.one("config.set", `{"changes":{"`+key+`":"no"},"request_id":"p2"}`)) != "bad_request" {
			t.Fatalf("%s: a push switch is true or false", key)
		}
		if r.code(r.one("config.set", `{"changes":{"`+key+`":false},"agent":"alice","request_id":"p3"}`)) != "bad_request" {
			t.Fatalf("%s: a push switch has no per-agent value", key)
		}
		r.result(r.one("config.set", `{"changes":{"`+key+`":null},"request_id":"p4"}`))
		if strings.Contains(r.file("config.yaml"), key) {
			t.Fatalf("%s: null clears it back to the default", key)
		}
	}
}

func TestAccountSetWritesConfigAndRefusesWhatNeedsTheProfile(t *testing.T) {
	r := newRig(t)
	if r.code(r.one("account.set", `{"account":"nobody","label":"X","request_id":"a1"}`)) != "not_found" {
		t.Fatal("no such account")
	}
	res := r.result(r.one("account.set", `{"account":"main","label":"Work","recover":false,"cycle_end":"2030-01-31","request_id":"a3"}`))
	if res["said"] != "alias Work; usage recovery off; main: last day 2030-01-31" {
		t.Fatalf("%v", res)
	}
	want := map[string]any{"label": "Work", "usage_recover": false, "month_cycle": true, "sub_end": "2030-01-31"}
	if got := r.account("main"); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("row %v, want %v", got, want)
	}
	if r.file("config.yaml") != "" {
		t.Fatal("an account's settings are not written to config.yaml")
	}
	if r.result(r.one("account.set", `{"account":"main","label":"Work","request_id":"a4"}`))["said"] != "nothing changed" {
		t.Fatal("what is already so changes nothing")
	}
	r.result(r.one("account.set", `{"account":"main","label":"","recover":true,"cycle_end":null,"request_id":"a5"}`))
	if got := r.account("main"); fmt.Sprint(got) != fmt.Sprint(map[string]any{"month_cycle": true}) {
		t.Fatalf("a cleared alias, end day and recovery go back to the default: %v", got)
	}
	if r.code(r.one("account.set", `{"account":"main","cycle":true,"request_id":"a6"}`)) != "refused" || r.account("main")["month_cycle"] != true {
		t.Fatal("the cycle on with no end day: refused, nothing written")
	}
	if r.code(r.one("account.set", `{"account":"main","plan_fee":-1,"request_id":"a7"}`)) != "bad_request" {
		t.Fatal("a fee under 0 is refused")
	}
	if res := r.result(r.one("account.set", `{"account":"main","plan_fee":150,"request_id":"a8"}`)); res["said"] != "main: plan fee $150 a month" ||
		r.account("main")["plan_fee"] != 150.0 {
		t.Fatalf("a fee of its own: %v %v", res, r.account("main"))
	}
	if res := r.result(r.one("account.set", `{"account":"main","plan_fee":null,"request_id":"a9"}`)); res["said"] != "main: plan fee is the plan's" ||
		r.account("main")["plan_fee"] != nil {
		t.Fatalf("null goes back to the plan's fee: %v", res)
	}
}

func (auth) SessionsReadable() error { return nil }

func TestAccountWakeEndsTheStallAndSaysTheFailuresBeforeItAreOld(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude")
	os.MkdirAll(dir, 0o755)
	cred := filepath.Join(dir, ".credentials.json")
	os.WriteFile(cred, []byte("c"), 0o600)
	old := time.Now().Add(-time.Hour)
	os.Chtimes(cred, old, old)
	accounts := team.Accounts{Home: r.home}
	if r.code(r.one("account.wake", `{"account":"main","request_id":"u1"}`)) != "refused" {
		t.Fatal("an account that is not stalled has nothing to wake")
	}
	if _, err := accounts.StallAccount("main", "oauth_org_not_allowed", "refused", time.Now()); err != nil {
		t.Fatal(err)
	}
	if res := r.result(r.one("account.wake", `{"account":"main","request_id":"u2"}`)); res["said"] != "main: STALLED -> usable" {
		t.Fatalf("%v", res)
	}
	var n int
	r.e.DB.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'account_woken' AND account = 'main'").Scan(&n)
	if accounts.Stalled("main") != nil || n != 1 {
		t.Fatalf("still stalled, or %d account_woken events", n)
	}
}

func TestAccountWakeForgetsTheModelsItRefused(t *testing.T) {
	r := newRig(t)
	os.MkdirAll(filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude"), 0o755)
	if err := db.RefuseModel(r.e.DB, "main", "m1", 1); err != nil {
		t.Fatal(err)
	}
	if res := r.result(r.one("account.wake", `{"account":"main","request_id":"u1"}`)); res["said"] != "main: STALLED -> usable" {
		t.Fatalf("%v", res)
	}
	if got, _ := db.RefusedBy(r.e.DB, "m1"); got["main"] {
		t.Fatalf("still refused: %v", got)
	}
}

func TestAccountReadUsageAsksThePollAndNeedsALogin(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(teamtest.AccountDir(t, r.home, "main"), ".claude")
	os.MkdirAll(dir, 0o755)
	if r.code(r.one("account.read_usage", `{"account":"main","request_id":"r1"}`)) != "refused" {
		t.Fatal("an account with no login has no usage to read")
	}
	os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte("c"), 0o600)
	if res := r.result(r.one("account.read_usage", `{"account":"main","request_id":"r2"}`)); res["accepted"] != true {
		t.Fatalf("%v", res)
	}
	var n int
	if r.e.DB.QueryRow("SELECT COUNT(*) FROM meta WHERE name = 'usage-read-now:main'").Scan(&n); n != 1 {
		t.Fatal("no ask for the poll")
	}
	if r.code(r.one("account.read_usage", `{"account":"nope","request_id":"r3"}`)) != "not_found" {
		t.Fatal("an unknown account is not_found")
	}
}

func TestAccountSetPausesAndResumesAnAccount(t *testing.T) {
	r := newRig(t)
	os.MkdirAll(teamtest.AccountDir(t, r.home, "main"), 0o755)
	if res := r.result(r.one("account.set", `{"account":"main","paused":true,"request_id":"p1"}`)); r.account("main")["paused"] != true {
		t.Fatalf("%v %v", res, r.account("main"))
	}
	if res := r.result(r.one("account.set", `{"account":"main","paused":true,"request_id":"p2"}`)); res["said"] != "nothing changed" {
		t.Fatalf("a second pause changes nothing: %v", res)
	}
	if r.result(r.one("account.set", `{"account":"main","paused":false,"request_id":"p3"}`)); r.account("main")["paused"] != nil {
		t.Fatalf("a resume leaves %v", r.account("main"))
	}
	if r.code(r.one("account.set", `{"account":"main","paused":"yes","request_id":"p4"}`)) != "bad_request" {
		t.Fatal("paused is true or false")
	}
}

func TestTheDefaultModelAndEffortPerVendor(t *testing.T) {
	r := newRig(t)
	r.result(r.one("config.set", `{"changes":{"default_model_claude":"opus","default_effort_codex":"xhigh","default_model_codex":"gpt-5.1-codex"},"request_id":"d1"}`))
	if got := r.file("config.yaml"); !strings.Contains(got, "default_model_claude: opus") || !strings.Contains(got, "default_effort_codex: xhigh") {
		t.Fatalf("%q", got)
	}
	for i, bad := range []string{`{"default_effort_claude":"huge"}`, `{"default_model_claude":"two words"}`, `{"default_model_codex":""}`, `{"default_model_codex":"--yolo"}`,
		`{"default_model_opencode":"x"}`} {
		if r.code(r.one("config.set", `{"changes":`+bad+`,"request_id":"d`+strconv.Itoa(i+2)+`"}`)) != "bad_request" {
			t.Fatalf("%s was taken", bad)
		}
	}
	if r.code(r.one("config.set", `{"changes":{"default_model_claude":"haiku"},"agent":"alice","request_id":"d9"}`)) != "bad_request" {
		t.Fatal("a default for new agents has no per-agent value")
	}
}

// Writing a setting node.status shows (cluster_name) tells the nodes topic; another setting does not.
func TestASettingNodeStatusShowsTellsTheNodesTopic(t *testing.T) {
	r := newRig(t)
	told := 0
	r.e.NodesChanged = func() { told++ }
	r.result(r.one("config.set", `{"changes":{"cost_ask_times":12},"request_id":"p1"}`))
	if told != 0 {
		t.Fatal("another setting told the nodes topic")
	}
	r.result(r.one("config.set", `{"changes":{"cluster_name":"home"},"request_id":"p5"}`))
	if told != 1 {
		t.Fatalf("the nodes topic was told %d times, want 1", told)
	}
}
