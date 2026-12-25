package proposalwrites

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/kit/sqltext"
)

// askSecrets is alice's secret proposal with args; it answers the reply and the proposal's wire id (0 when refused).
func (r *rig) askSecrets(rid, args string) (map[string]any, int64) {
	r.t.Helper()
	m := r.callAs("alice", "proposal.propose", fmt.Sprintf(`{"kind":"secret","args":%s,"why":"the eval calls the API","request_id":%q}`, args, rid))
	res, _ := m["result"].(map[string]any)
	n, _ := res["proposal"].(float64)
	return m, int64(n)
}

func (r *rig) secretView(id int64) map[string]any {
	r.t.Helper()
	v := r.e.ProposalView(fmt.Sprintf("%08x", id))
	if v == nil {
		r.t.Fatalf("no proposal %d", id)
	}
	return v
}

func (r *rig) saveSecrets(id int64, subject, values, rid string) map[string]any {
	return r.call("proposal.secret_save", fmt.Sprintf(`{"proposal":%d,"subject":%q,"values":%s,"request_id":%q}`, id, subject, values, rid))
}

func TestASecretAskIsCheckedAndListsWhatIsKeptAlready(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	for name, args := range map[string]string{
		"a bad name": `{"name":"alice","secrets":["1X"]}`, "Handline's own": `{"name":"alice","secrets":["HANDLINE_AGENT"]}`,
		"no name": `{"name":"alice","secrets":[]}`, "a bad scope": `{"name":"alice","secrets":["KEY"],"scope":"cluster"}`,
	} {
		if m, id := r.askSecrets("bad-"+name, args); id != 0 || m["error"] == nil {
			t.Errorf("%s was raised: %v", name, m)
		}
	}
	if m := r.call("proposal.propose", `{"kind":"secret","args":{"name":"alice","secrets":["KEY"]},"why":"x","request_id":"own"}`); m["error"] == nil {
		t.Fatalf("the owner asked himself: %v", m)
	}
	accepted(t, r.call("secret.set", `{"name":"KEPT","agent":"alice","value":"v","runs_only":true,"request_id":"k1"}`))
	accepted(t, r.call("secret.set", `{"name":"ENVONLY","agent":"alice","value":"v","request_id":"k2"}`))
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["KEPT","NEW","ENVONLY"],"files":["P8"],"runs_only":true}`)
	v := r.secretView(id)
	s := v["secret"].(map[string]any)
	got := map[string]map[string]any{}
	for _, row := range s["names"].([]any) {
		m := row.(map[string]any)
		got[m["name"].(string)] = m
	}
	if s["scope"] != "agent" || len(got) != 4 || got["P8"]["file"] != true || got["NEW"]["file"] != false || got["NEW"]["runs_only"] != true {
		t.Fatalf("the ask: %v", s)
	}
	if got["KEPT"]["kept_at"] == nil || got["NEW"]["kept_at"] != nil || got["ENVONLY"]["kept_at"] != nil {
		t.Fatalf("kept_at is the one kept at that scope and mode: %v", s)
	}
	if v["kind"] != "secret" || v["diff"] != "keep the secrets ENVONLY, KEPT, NEW, P8 for <@"+r.who("alice")+">, for runs only" {
		t.Fatalf("the card: %v", v)
	}
	if m := r.decide(id, "approve", v["subject"].(string), "d1"); m["error"] == nil {
		t.Fatalf("approved with no values: %v", m)
	}
	_, ws := r.askSecrets("p2", `{"name":"alice","secrets":["TEAM_KEY"],"scope":"workspace"}`)
	if s := r.secretView(ws)["secret"].(map[string]any); s["scope"] != "workspace" {
		t.Fatalf("the workspace ask: %v", s)
	}
}

func TestTheOwnersValuesAreKeptAllOrNoneAndInNoRowEventOrReply(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	const value, other = "sk-never-shown-1", "sk-never-shown-2"
	accepted(t, r.call("secret.set", `{"name":"KEPT","agent":"alice","value":"old","request_id":"k1"}`))
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["KEPT","NEW","FILE"]}`)
	subject := r.secretView(id)["subject"].(string)
	alice := r.who("alice")
	values := func() map[string]string {
		v, err := secrets.New(r.home).Values(alice, "")
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	var replies []string
	for name, c := range map[string]struct{ values, want string }{
		"a missing value":  {fmt.Sprintf(`{"NEW":%q}`, value), "give a value for FILE"},
		"a name not asked": {fmt.Sprintf(`{"NEW":%q,"FILE":"f","OTHER":"x"}`, value), "OTHER was not asked"},
		"a binary value":   {fmt.Sprintf(`{"NEW":%q,"FILE":"a\u0000b"}`, value), "a binary file cannot be kept"},
	} {
		m := r.saveSecrets(id, subject, c.values, "bad-"+name)
		b, _ := json.Marshal(m)
		replies = append(replies, string(b))
		if !strings.Contains(fmt.Sprint(m["error"]), c.want) {
			t.Errorf("%s: %v", name, m)
		}
	}
	if v := values(); v["NEW"] != "" || v["FILE"] != "" {
		t.Fatalf("a refused answer kept a value: %v", v)
	}
	if m := r.saveSecrets(id, "stale", fmt.Sprintf(`{"NEW":%q,"FILE":"f"}`, value), "stale"); m["error"] == nil {
		t.Fatalf("an answer to another draft: %v", m)
	}
	if m := r.callAs("alice", "proposal.secret_save", fmt.Sprintf(`{"proposal":%d,"subject":%q,"values":{"NEW":"x","FILE":"f"},"request_id":"own"}`, id, subject)); m["error"] == nil {
		t.Fatalf("the agent answered its own ask: %v", m)
	}
	m := r.saveSecrets(id, subject, fmt.Sprintf(`{"NEW":%q,"FILE":%q,"KEPT":""}`, value, other), "ok")
	accepted(t, m)
	b, _ := json.Marshal(m)
	replies = append(replies, string(b))
	if v := values(); v["NEW"] != value || v["FILE"] != other || v["KEPT"] != "old" {
		t.Fatalf("kept: %v", v)
	}
	if st := r.secretView(id)["state"]; st != "approved" {
		t.Fatalf("the answer approved it: %v", st)
	}
	if again := r.saveSecrets(id, subject, `{"NEW":"y","FILE":"z"}`, "again"); gate(again) != "settled" || values()["NEW"] != value {
		t.Fatalf("a settled ask answered again: %v", again)
	}
	r.e.Say.Wait()
	var told string
	if err := r.db.QueryRow("SELECT body FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", alice).Scan(&told); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(told, "saved: FILE, KEPT, NEW (in your next session)") {
		t.Fatalf("the agent is told the names: %q", told)
	}
	for _, rep := range replies {
		if strings.Contains(rep, value) || strings.Contains(rep, other) {
			t.Fatalf("a reply shows a value: %s", rep)
		}
	}
	noRowHolds(t, r.db, value, other)
	err := filepath.WalkDir(r.home, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || strings.HasPrefix(p, secrets.New(r.home).Folder()) {
			return err
		}
		b, rerr := os.ReadFile(p)
		if rerr == nil && (strings.Contains(string(b), value) || strings.Contains(string(b), other)) {
			t.Errorf("%s holds a value", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// One ask may add, delete and move: a delete or move of a name not kept, or a move to the mode it is in alone, is refused when proposed;
// the card lists each name's change; the answer makes them all, or none, one secret per name after, with no value in a row, event or
// reply; and the agent is told what was done to which names.
func TestAMixedAskAddsDeletesAndMovesAllOrNone(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	const added, moved = "sk-added-never-shown", "sk-moved-never-shown"
	accepted(t, r.call("secret.set", `{"name":"OLD","agent":"alice","value":"old","request_id":"k1"}`))
	accepted(t, r.call("secret.set", fmt.Sprintf(`{"name":"MOVE","agent":"alice","value":%q,"request_id":"k2"}`, moved)))
	accepted(t, r.call("secret.set", `{"name":"BACK","agent":"alice","value":"back","runs_only":true,"request_id":"k3"}`))
	for name, c := range map[string]struct{ args, want string }{
		"a delete not kept":     {`{"name":"alice","remove":["NONE"]}`, "NONE is not kept"},
		"a move not kept":       {`{"name":"alice","to_runs":["NONE"]}`, "NONE is not kept"},
		"a move to its mode":    {`{"name":"alice","to_env":["MOVE"]}`, "MOVE is kept for your sessions already"},
		"a name twice":          {`{"name":"alice","secrets":["OLD"],"remove":["OLD"]}`, "OLD is named twice"},
		"a runs move to itself": {`{"name":"alice","to_runs":["BACK"]}`, "BACK is kept for runs only already"},
	} {
		if m, id := r.askSecrets("bad-"+name, c.args); id != 0 || !strings.Contains(fmt.Sprint(m["error"]), c.want) {
			t.Errorf("%s: %v", name, m)
		}
	}
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["NEW"],"remove":["OLD"],"to_runs":["MOVE"],"to_env":["BACK"]}`)
	v := r.secretView(id)
	got := map[string]string{}
	for _, row := range v["secret"].(map[string]any)["names"].([]any) {
		m := row.(map[string]any)
		got[m["name"].(string)] = fmt.Sprintf("%v %v %v %v", m["op"], m["runs_only"], m["from_runs_only"], m["kept_at"] != nil)
	}
	want := map[string]string{"NEW": "add false <nil> false", "OLD": "remove false <nil> true", "MOVE": "mode true false true", "BACK": "mode false true true"}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("the card's names: %v", got)
	}
	alice := r.who("alice")
	if v["diff"] != "keep the secrets NEW for <@"+alice+">\nmove MOVE of <@"+alice+"> to runs only\nmove BACK of <@"+alice+"> to its sessions\ndelete OLD of <@"+alice+">" {
		t.Fatalf("the card's lines: %q", v["diff"])
	}
	subject := v["subject"].(string)
	if m := r.saveSecrets(id, subject, `{"MOVE":"x"}`, "bad-value"); !strings.Contains(fmt.Sprint(m["error"]), "MOVE was not asked") {
		t.Fatalf("a value for a moved name: %v", m)
	}
	accepted(t, r.call("secret.remove", `{"name":"BACK","agent":"alice","runs_only":true,"request_id":"gone"}`))
	if m := r.saveSecrets(id, subject, fmt.Sprintf(`{"NEW":%q}`, added), "gone"); !strings.Contains(fmt.Sprint(m["error"]), "BACK is no longer kept") {
		t.Fatalf("a move of a name gone meanwhile: %v", m)
	}
	list := func() string {
		es, _ := secrets.New(r.home).List()
		var out []string
		for _, e := range es {
			out = append(out, fmt.Sprintf("%s:%v", e.Name, e.Runs))
		}
		return strings.Join(out, " ")
	}
	if l := list(); l != "MOVE:false OLD:false" {
		t.Fatalf("a refused answer changed the secrets: %s", l)
	}
	accepted(t, r.call("secret.set", `{"name":"BACK","agent":"alice","value":"back","runs_only":true,"request_id":"k4"}`))
	m := r.saveSecrets(id, subject, fmt.Sprintf(`{"NEW":%q}`, added), "ok")
	accepted(t, m)
	if l := list(); l != "BACK:false NEW:false MOVE:true" {
		t.Fatalf("after the answer: %s", l)
	}
	if f, _, _ := secrets.New(r.home).RunFiles(alice, "", []string{"MOVE"}); f["MOVE"] == "" {
		t.Fatalf("MOVE is not kept for runs: %v", f)
	}
	r.e.Say.Wait()
	var told string
	if err := r.db.QueryRow("SELECT body FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", alice).Scan(&told); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(told, "saved: NEW (in your next session); moved to runs only: MOVE; moved to your sessions: BACK (in your next session); deleted: OLD") {
		t.Fatalf("the agent is told: %q", told)
	}
	b, _ := json.Marshal(m)
	if strings.Contains(string(b), added) || strings.Contains(string(b), moved) {
		t.Fatalf("the reply shows a value: %s", b)
	}
	noRowHolds(t, r.db, added, moved)
}

// An ask that only moves and deletes kept secrets carries no value to give, so a plain Allow answers it.
func TestAnAllowAnswersAnAskThatGivesNoValue(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	accepted(t, r.call("secret.set", `{"name":"MOVE","agent":"alice","value":"m","request_id":"k1"}`))
	accepted(t, r.call("secret.set", `{"name":"OLD","agent":"alice","value":"o","request_id":"k2"}`))
	_, id := r.askSecrets("p1", `{"name":"alice","to_runs":["MOVE"],"remove":["OLD"]}`)
	subject := r.secretView(id)["subject"].(string)
	if m := r.decide(id, "approve", "stale", "stale"); gate(m) != "proposal_changed" {
		t.Fatalf("an Allow of another draft: %v", m)
	}
	accepted(t, r.decide(id, "approve", subject, "d1"))
	es, _ := secrets.New(r.home).List()
	if len(es) != 1 || es[0].Name != "MOVE" || !es[0].Runs {
		t.Fatalf("after the Allow: %+v", es)
	}
	if st := r.secretView(id)["state"]; st != "approved" {
		t.Fatalf("the Allow approved it: %v", st)
	}
}

func TestADeniedAskKeepsNothingAndTheAgentIsToldSo(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["NEW"],"scope":"workspace"}`)
	subject := r.secretView(id)["subject"].(string)
	accepted(t, r.call("proposal.decide", fmt.Sprintf(`{"proposal":%d,"decision":"reject","request_id":"r1"}`, id)))
	if m := r.saveSecrets(id, subject, `{"NEW":"v"}`, "late"); m["error"] == nil {
		t.Fatalf("a denied ask answered: %v", m)
	}
	if all, _ := secrets.New(r.home).List(); len(all) != 0 {
		t.Fatalf("kept: %v", all)
	}
	r.e.Say.Wait()
	var told string
	if err := r.db.QueryRow("SELECT body FROM requests WHERE target = ? ORDER BY id DESC LIMIT 1", r.who("alice")).Scan(&told); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(told, "was rejected") {
		t.Fatalf("told: %q", told)
	}
}

func TestAWorkspaceAskKeepsTheValuesForTheWorkspace(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["TEAM_KEY"],"scope":"workspace"}`)
	accepted(t, r.saveSecrets(id, r.secretView(id)["subject"].(string), `{"TEAM_KEY":"w"}`, "ok"))
	all, err := secrets.New(r.home).List()
	if err != nil || len(all) != 1 || all[0].Scope != secrets.Workspace || all[0].Runs {
		t.Fatalf("kept: %+v %v", all, err)
	}
}

// noRowHolds fails when a row of any table of d holds one of values.
func noRowHolds(t *testing.T, d *sql.DB, values ...string) {
	t.Helper()
	var tables []string
	rows, err := d.Query("SELECT name FROM sqlite_master WHERE type = 'table'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		tables = append(tables, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, tb := range tables {
		for _, text := range tableText(t, d, tb) {
			for _, v := range values {
				if strings.Contains(text, v) {
					t.Errorf("table %s holds a value", tb)
				}
			}
		}
	}
}

// tableText is each row of table tb as one text.
func tableText(t *testing.T, d *sql.DB, tb string) []string {
	t.Helper()
	cols, err := d.Query(string("SELECT * FROM " + sqltext.Ident(tb)))
	if err != nil {
		return nil // a virtual table that cannot be read whole
	}
	defer cols.Close()
	names, _ := cols.Columns()
	var out []string
	for cols.Next() {
		vals := make([]any, len(names))
		ptrs := make([]any, len(names))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := cols.Scan(ptrs...); err != nil {
			t.Fatal(err)
		}
		var text strings.Builder
		for _, v := range vals {
			if b, ok := v.([]byte); ok {
				v = string(b)
			}
			fmt.Fprint(&text, v, " ")
		}
		out = append(out, text.String())
	}
	if err := cols.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAnAskEditedAfterTheOwnerReadItKeepsNothing(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	_, id := r.askSecrets("p1", `{"name":"alice","secrets":["KEY"],"runs_only":true}`)
	subject := r.secretView(id)["subject"].(string)
	pid := fmt.Sprintf("%08x", id)
	p, err := r.e.load(pid)
	if err != nil {
		t.Fatal(err)
	}
	p.pop("set.runs_only") // the agent edits its file: the value would reach its sessions
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	if m := r.saveSecrets(id, subject, `{"KEY":"v"}`, "s1"); !strings.Contains(fmt.Sprint(m["error"]), "changed after you read it") {
		t.Fatalf("an edited ask answered: %v", m)
	}
	if all, _ := secrets.New(r.home).List(); len(all) != 0 {
		t.Fatalf("kept: %v", all)
	}
}

func TestATempsSecretsAreKeptForItsAgentAndTheCardSaysSo(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	alice := r.who("alice")
	seat, err := team.NewSeat(r.db, alice, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := r.callAs(seat, "proposal.propose", `{"kind":"secret","args":{"name":"x","secrets":["KEY"]},"why":"w","request_id":"p1"}`)
	n, _ := m["result"].(map[string]any)["proposal"].(float64)
	v := r.secretView(int64(n))
	if v["agent"] != seat || v["diff"] != "keep the secrets KEY for <@"+alice+">" {
		t.Fatalf("the card: %v", v)
	}
	accepted(t, r.saveSecrets(int64(n), v["subject"].(string), `{"KEY":"v"}`, "s1"))
	if got, _ := secrets.New(r.home).Values(alice, ""); got["KEY"] != "v" {
		t.Fatalf("kept for the agent: %v", got)
	}
}

// An ask the agent edits to the cluster's scope, read so by the owner, changes no cluster secret: an ask is for the agent or its workspace.
func TestAnAskEditedToTheClusterScopeChangesNothing(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	accepted(t, r.call("secret.set", `{"name":"KEY","value":"cluster","request_id":"k1"}`))
	ws, err := team.SecretTarget(r.db, r.who("alice"), secrets.Workspace)
	if err != nil || ws == "" {
		t.Fatalf("alice's workspace: %q %v", ws, err)
	}
	if err := secrets.New(r.home).Set(secrets.Workspace, ws, "KEY", "team", secrets.ForSessions); err != nil {
		t.Fatal(err)
	}
	_, id := r.askSecrets("p1", `{"name":"alice","remove":["KEY"],"scope":"workspace"}`)
	p, err := r.e.load(fmt.Sprintf("%08x", id))
	if err != nil {
		t.Fatal(err)
	}
	p.set("set.scope", secrets.Cluster) // the target stays the workspace's, which a cluster scope also reads
	if err := r.e.save(p); err != nil {
		t.Fatal(err)
	}
	subject := r.secretView(id)["subject"].(string)
	if m := r.saveSecrets(id, subject, `{}`, "s1"); !strings.Contains(fmt.Sprint(m["error"]), "not the cluster") {
		t.Fatalf("a cluster ask answered: %v", m)
	}
	if v, _ := secrets.New(r.home).P.Get(secrets.NS, "cluster.KEY"); v != "cluster" {
		t.Fatalf("the cluster's KEY: %q", v)
	}
}
