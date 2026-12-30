package daemon

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
)

// A paired device is no agent, whoever its person is: the methods the contract keeps for an agent's own session are refused to a
// member's device and to an owner's before they run, so a device cannot record a hook under an agent's name, capture or drive an app on
// the main computer, or write an agent's progress and lessons. What a member's screens read is still theirs.
func TestAPairedDeviceIsRefusedTheMethodsOfAnAgentsOwnSession(t *testing.T) {
	t.Parallel()
	d := startNet(t)
	teamtest.Seed(t, d.cfg.Home, "alice", "bob")
	bob := teamtest.Key(t, d.cfg.Home, "bob")
	code, _ := pairCode(d.dev)
	owner := helloAs(t, d, joinAs(t, d, code, "owner-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	_, code = member(t, d, "Kim")
	kim := helloAs(t, d, joinAs(t, d, code, "kim-phone", "ios", "")["result"].(map[string]any)["token"].(string))
	events := func() (n int) {
		if err := d.db.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ?", bob).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := events()
	screen := fmt.Sprintf(`{"agent":%q,"app":"Finder","why":"look","ask":"k","action":"type","text":"x"}`, bob)
	for who, c := range map[string]*wsClient{"a member's device": kim, "an owner's device": owner} {
		for method, params := range map[string]string{
			"hook.record":    fmt.Sprintf(`{"agent":%q,"kind":"Stop","at":1,"data":{"transcript_path":"/nowhere"},"request_id":"h1"}`, bob),
			"subagent.start": fmt.Sprintf(`{"agent":%q,"session_id":"s","request_id":"s1"}`, bob),
			"screen.list":    fmt.Sprintf(`{"agent":%q}`, bob),
			"screen.shot":    screen,
			"screen.see":     screen,
			"screen.control": screen,
			"land.check":     fmt.Sprintf(`{"agent":%q,"tip":"abc1234"}`, bob),
			"land.handoff":   fmt.Sprintf(`{"agent":%q,"task":1,"to":"lander"}`, bob),
			"task.progress":  `{"note":"x","request_id":"p1"}`,
			"progress.get":   `{}`,
			"lesson.add":     `{"text":"x","task":1,"request_id":"l1"}`,
			"lesson.merge":   `{"ids":[1,2],"text":"x","request_id":"l2"}`,
		} {
			if r := rpcAs(c, method, params); gate(r) != "role" {
				t.Errorf("%s calls %s: %v, want it refused at gate role", who, method, r)
			}
		}
	}
	if after := events(); after != before {
		t.Errorf("the refused calls left %d events under the agent", after-before)
	}
	for _, method := range []string{"settings.list", "secrets.list", "spend.week", "report.day"} {
		if r := rpcAs(kim, method, `{}`); r["result"] == nil {
			t.Errorf("a member's device reads %s: %v", method, r)
		}
	}
	if r := rpcAs(kim, "report.numbers", `{"days":7}`); r["result"] == nil {
		t.Errorf("a member's device reads report.numbers: %v", r)
	}
}
