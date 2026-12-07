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
	os.WriteFile(filepath.Join(r.home, "config.yaml"), []byte("push_task_done: true\ndev_mode: true\n"), 0o644)
	res := r.result(r.one("config.set", `{"changes":{"bg_notice_s":120,"dev_mode":null},"request_id":"t1"}`))
	if res["said"] != "bg_notice_s set, dev_mode cleared" {
		t.Fatalf("%v", res)
	}
	if got := r.file("config.yaml"); !strings.Contains(got, "push_task_done: true") || !strings.Contains(got, "bg_notice_s: 120") || strings.Contains(got, "dev_mode") {
		t.Fatalf("the other settings stay: %q", got)
	}
	before := r.file("config.yaml")
	if r.code(r.one("config.set", `{"changes":{"bg_notice_s":5,"input_hold_idle_s":0},"request_id":"t2"}`)) != "bad_request" || r.file("config.yaml") != before {
		t.Fatal("nothing is written if any key is refused")
	}
	if r.code(r.one("config.set", `{"changes":{"input_hold_idle_s":2},"agent":"alice","request_id":"t3"}`)) != "bad_request" {
		t.Fatal("input_hold_idle_s has no per-agent value")
	}
	r.result(r.one("config.set", `{"changes":{"park_timeout_s":60},"agent":"alice","request_id":"t4"}`))
	if r.setting("alice", "park_timeout_s") != "60" {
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
	for i, key := range []string{"compact_at_task_end", "compact_now_stops_turn", "no_silence_reminder", "lean_prompt"} {
		r.result(r.one("config.set", `{"changes":{"`+key+`":true},"agent":"alice","request_id":"c`+string(rune('0'+i))+`"}`))
		if r.setting("alice", key) != "true" || strings.Contains(r.file("config.yaml"), key) {
			t.Fatalf("%s is the agent's own, not the config's", key)
		}
	}
	if r.code(r.one("config.set", `{"changes":{"screencapture_via_handline":true},"agent":"alice","request_id":"t8"}`)) != "bad_request" {
		t.Fatal("screencapture_via_handline has no per-agent value")
	}
	r.result(r.one("config.set", `{"changes":{"screencapture_via_handline":true},"request_id":"t9"}`))
	r.result(r.one("config.set", `{"changes":{"account_split":null},"agent":"alice","request_id":"t6"}`))
	if r.setting("alice", "account_split") != "" {
		t.Fatal("null clears the agent's own")
	}
	// how long a gate waits for a pull request to land: a whole number of seconds, at least 1, for the whole home
	r.result(r.one("config.set", `{"changes":{"landed_deadline_s":172800},"request_id":"t10"}`))
	if !strings.Contains(r.file("config.yaml"), "landed_deadline_s: 172800") || team.LandedDeadline(r.home) != 172800 {
		t.Fatalf("landed_deadline_s: %q", r.file("config.yaml"))
	}
	for i, bad := range []string{`{"landed_deadline_s":0}`, `{"landed_deadline_s":"7d"}`} {
		if r.code(r.one("config.set", fmt.Sprintf(`{"changes":%s,"request_id":"t11-%d"}`, bad, i))) != "bad_request" {
			t.Fatalf("%s was taken", bad)
		}
	}
	if r.code(r.one("config.set", `{"changes":{"landed_deadline_s":3600},"agent":"alice","request_id":"t12"}`)) != "bad_request" {
		t.Fatal("landed_deadline_s has no per-agent value")
	}
	r.result(r.one("config.set", `{"changes":{"landed_deadline_s":null},"request_id":"t13"}`))
	if team.LandedDeadline(r.home) != team.LandedDeadlineS {
		t.Fatal("null puts the week back")
	}
}

func TestTheLoadLimitsAreWholeNumbersForTheWholeMachine(t *testing.T) {
	r := newRig(t)
	r.result(r.one("config.set", `{"changes":{"host_active_cap":0,"load_per_core_pct":200,"ram_free_min_pct":100},"request_id":"l1"}`))
	if got := r.file("config.yaml"); !strings.Contains(got, "host_active_cap: 0") || !strings.Contains(got, "load_per_core_pct: 200") ||
		!strings.Contains(got, "ram_free_min_pct: 100") {
		t.Fatalf("%q", got)
	}
	for i, bad := range []string{`{"ram_free_min_pct":101}`, `{"host_active_cap":-1}`, `{"load_per_core_pct":1.5}`} {
		if r.code(r.one("config.set", `{"changes":`+bad+`,"request_id":"l`+strconv.Itoa(i+2)+`"}`)) != "bad_request" {
			t.Fatalf("%s was taken", bad)
		}
	}
	if r.code(r.one("config.set", `{"changes":{"host_active_cap":2},"agent":"alice","request_id":"l9"}`)) != "bad_request" {
		t.Fatal("a load limit has no per-agent value")
	}
}

// The old per-kind limits are unknown keys now: a shared run is what takes turns.
func TestTheOldLeaseLimitsAreRefused(t *testing.T) {
	r := newRig(t)
	for i, key := range []string{"heavy_max", "simulator_max", "browser_max"} {
		if r.code(r.one("config.set", `{"changes":{"`+key+`":1},"request_id":"m`+strconv.Itoa(i)+`"}`)) != "bad_request" {
			t.Fatalf("%s was taken", key)
		}
	}
}

func TestThePortRangeIsWrittenAsLoHiAndRefusedOtherwise(t *testing.T) {
	r := newRig(t)
	r.result(r.one("config.set", `{"changes":{"port_range":"4000-4999"},"request_id":"p1"}`))
	if got := r.file("config.yaml"); !strings.Contains(got, "port_range: 4000-4999") {
		t.Fatalf("%q", got)
	}
	for i, bad := range []string{`"4999-4000"`, `"4000"`, `4000`, `"0-10"`, `"80-90"`, `"5000-4000"`, `"0-70000"`, `"99999-99999"`, `" 4000 - 4999 "`, `"+4000-4999"`} {
		if r.code(r.one("config.set", `{"changes":{"port_range":`+bad+`},"request_id":"p`+strconv.Itoa(i+2)+`"}`)) != "bad_request" {
			t.Fatalf("%s was taken", bad)
		}
	}
	r.result(r.one("config.set", `{"changes":{"port_range":null},"request_id":"p9"}`))
	if got := r.file("config.yaml"); strings.Contains(got, "port_range") {
		t.Fatalf("cleared: %q", got)
	}
}

func TestEveryPushSwitchIsAFounderFlagForTheWholeTeam(t *testing.T) {
	for _, key := range []string{"push_allow", "push_decide", "push_review", "push_done", "push_by_hand", "push_prompt_asked", "push_task_done", "push_stall", "push_account_out", "push_only_away", "push_sound"} {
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

func TestTheOffByDefaultSwitchesAreFounderFlagsForTheWholeTeam(t *testing.T) {
	for _, key := range []string{"context_clear_past_background", "chat_transcript_rows", "blocker_alarm"} {
		r := newRig(t)
		r.result(r.one("config.set", `{"changes":{"`+key+`":true},"request_id":"c1"}`))
		if !strings.Contains(r.file("config.yaml"), key+": true") {
			t.Fatalf("%s: %q", key, r.file("config.yaml"))
		}
		for i, bad := range []string{`{"changes":{"` + key + `":1}`, `{"changes":{"` + key + `":true},"agent":"alice"`} {
			if r.code(r.one("config.set", bad+`,"request_id":"c`+strconv.Itoa(i+2)+`"}`)) != "bad_request" {
				t.Fatalf("%s: only true or false, for the whole team", bad)
			}
		}
	}
}

func TestTheHandoffPromptIsOneLineOfTextGloballyOrForOneAgent(t *testing.T) {
	r := newRig(t)
	r.result(r.one("config.set", `{"changes":{"handoff_prompt":"Write {path}: what is next, 100%."},"request_id":"h1"}`))
	if got := r.file("config.yaml"); !strings.Contains(got, `handoff_prompt: "Write {path}: what is next, 100%."`) {
		t.Fatalf("%q", got)
	}
	r.result(r.one("config.set", `{"changes":{"handoff_prompt":"alice: {path}, what is next"},"agent":"alice","request_id":"h2"}`))
	if r.setting("alice", "handoff_prompt") != "alice: {path}, what is next" {
		t.Fatal("the agent's own setting")
	}
	for i, bad := range []string{`"two\nlines"`, `"` + strings.Repeat("x", LineMax+1) + `"`, `7`} {
		if r.code(r.one("config.set", `{"changes":{"handoff_prompt":`+bad+`},"request_id":"hb`+strconv.Itoa(i)+`"}`)) != "bad_request" {
			t.Fatalf("accepted %.20s", bad)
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

// Writing a setting node.status shows (node_build_auto, cluster_name) tells the nodes topic; another setting does not.
func TestASettingNodeStatusShowsTellsTheNodesTopic(t *testing.T) {
	r := newRig(t)
	told := 0
	r.e.NodesChanged = func() { told++ }
	r.result(r.one("config.set", `{"changes":{"bg_notice_s":120},"request_id":"p1"}`))
	if told != 0 {
		t.Fatal("another setting told the nodes topic")
	}
	r.result(r.one("config.set", `{"changes":{"node_build_auto":false},"request_id":"p4"}`))
	r.result(r.one("config.set", `{"changes":{"cluster_name":"home"},"request_id":"p5"}`))
	if told != 2 {
		t.Fatalf("the nodes topic was told %d times, want 2", told)
	}
}
