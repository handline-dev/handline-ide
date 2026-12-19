package proposalwrites

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/secrets"
)

func TestASecretIsTheFoundersToSetAndItsValueIsInNoReplyEventOrRow(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	const value = "sk-value-never-shown"
	if m := r.callAs("alice", "secret.set", fmt.Sprintf(`{"name":"TOKEN","value":%q,"request_id":"x0"}`, value)); m["error"] == nil {
		t.Fatalf("an agent set a secret: %v", m)
	}
	var replies []string
	for i, p := range []string{`"name":"TOKEN"`, `"name":"TOKEN","agent":"bob"`} {
		m := r.call("secret.set", fmt.Sprintf(`{%s,"value":%q,"request_id":"s%d"}`, p, value, i))
		accepted(t, m)
		b, _ := json.Marshal(m)
		replies = append(replies, string(b))
	}
	if m := r.call("secret.set", `{"name":"HANDLINE_AGENT","value":"x","request_id":"s9"}`); m["error"] == nil {
		t.Fatalf("Handline's own name kept: %v", m)
	}
	for i, binary := range []string{`"k\u0000ey"`, `"k\ufffdey"`} { // a binary file read as text: a NUL, or a byte that is not UTF-8
		if m := r.call("secret.set", fmt.Sprintf(`{"name":"KEY","value":%s,"runs_only":true,"request_id":"b%d"}`, binary, i)); !strings.Contains(fmt.Sprint(m["error"]), "a binary file cannot be kept") {
			t.Fatalf("a binary value kept: %v", m)
		}
	}
	for _, as := range []string{"alice", "bob"} {
		m := r.callAs(as, "secrets.list", fmt.Sprintf(`{"agent":%q}`, as))
		b, _ := json.Marshal(m)
		replies = append(replies, string(b))
		list, _ := m["result"].(map[string]any)["secrets"].([]any)
		if len(list) != 1 {
			t.Fatalf("%s's list: %v", as, m)
		}
		want := map[string]string{"alice": "cluster", "bob": "agent"}[as]
		if e := list[0].(map[string]any); e["name"] != "TOKEN" || e["scope"] != want || e["set_at"] == "" {
			t.Fatalf("%s's entry: %v", as, e)
		}
	}
	for _, rep := range replies {
		if strings.Contains(rep, value) {
			t.Fatalf("a reply shows the value: %s", rep)
		}
	}
	noRowHolds(t, r.db, value)
	accepted(t, r.call("secret.remove", `{"name":"TOKEN","agent":"bob","request_id":"r1"}`))
	if v, _ := secrets.New(r.home).Values(r.who("bob"), ""); v["TOKEN"] != value {
		t.Fatalf("after the agent's goes, the cluster's: %v", v)
	}
}

// secret.mode moves a kept secret between the agents' sessions and runs only: one secret of the name after, the value in no reply, event
// or row, the same mode again no change, a name not kept refused, and only the founder's.
func TestSecretModeMovesAKeptSecretWithoutItsValue(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	const value = "sk-mode-value-never-shown"
	accepted(t, r.call("secret.set", fmt.Sprintf(`{"name":"TOKEN","value":%q,"agent":"bob","request_id":"s1"}`, value)))
	if m := r.callAs("alice", "secret.mode", `{"name":"TOKEN","agent":"bob","runs_only":true,"request_id":"x0"}`); m["error"] == nil {
		t.Fatalf("an agent changed a secret's mode: %v", m)
	}
	var replies []string
	for i, runs := range []bool{true, true, false} {
		m := r.call("secret.mode", fmt.Sprintf(`{"name":"TOKEN","agent":"bob","runs_only":%v,"request_id":"m%d"}`, runs, i))
		accepted(t, m)
		b, _ := json.Marshal(m)
		replies = append(replies, string(b))
		list, _ := secrets.New(r.home).List()
		if len(list) != 1 || list[0].Runs != runs {
			t.Fatalf("after runs_only %v: %+v", runs, list)
		}
	}
	if v, _ := secrets.New(r.home).Values(r.who("bob"), ""); v["TOKEN"] != value {
		t.Fatalf("back in the sessions: %v", v)
	}
	if m := r.call("secret.mode", `{"name":"OTHER","agent":"bob","runs_only":true,"request_id":"m9"}`); !strings.Contains(fmt.Sprint(m["error"]), "OTHER is not kept for the agent") {
		t.Fatalf("a name not kept: %v", m)
	}
	if m := r.call("secret.mode", `{"name":"TOKEN","agent":"bob","request_id":"m8"}`); m["error"] == nil {
		t.Fatalf("no runs_only: %v", m)
	}
	for _, rep := range replies {
		if strings.Contains(rep, value) {
			t.Fatalf("a reply shows the value: %s", rep)
		}
	}
	noRowHolds(t, r.db, value)
}

// A secret set, listed or removed on a helper is its agent's, which the helper's sessions are given.
func TestASecretSetOnAHelperIsItsAgents(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	r := newRig(t)
	bob := r.who("bob")
	seat, err := team.NewSeat(r.db, bob, 1)
	if err != nil {
		t.Fatal(err)
	}
	accepted(t, r.call("secret.set", fmt.Sprintf(`{"name":"TOKEN","agent":%q,"value":"v","request_id":"h1"}`, seat)))
	if v, err := secrets.New(r.home).Values(bob, ""); err != nil || v["TOKEN"] != "v" {
		t.Fatalf("kept for the agent: %v %v", v, err)
	}
	m := r.call("secrets.list", fmt.Sprintf(`{"agent":%q}`, seat))
	if list, _ := m["result"].(map[string]any)["secrets"].([]any); len(list) != 1 || list[0].(map[string]any)["target"] != bob {
		t.Fatalf("the helper's list: %v", m)
	}
	accepted(t, r.call("secret.remove", fmt.Sprintf(`{"name":"TOKEN","agent":%q,"request_id":"h2"}`, seat)))
	if v, err := secrets.New(r.home).Values(bob, ""); err != nil || len(v) != 0 {
		t.Fatalf("after a remove on the helper: %v %v", v, err)
	}
}
