package teams

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/rpctest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }
func (a auth) SessionsReadable() error    { return nil }

func TestTheOwnerAndTheWorkspacesOwnAgentsChangeItsTeams(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/api", "gp/ui", "other/x")
	api, stranger := teamtest.Key(t, home, "gp/api"), teamtest.Key(t, home, "other/x")
	ws, _, err := team.WorkspaceID(d, "gp")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	call := func(as, method, params string) map[string]any {
		n++
		s := rpc.NewServer(auth{as}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		Register(s)
		return rpctest.Call(t, s, "founder", fmt.Sprintf(
			`{"jsonrpc":"2.0","id":2,"method":%q,"params":{"workspace":"w%d",%s,"request_id":"r%d"}}`, method, ws, params, n))[0]
	}
	done := func(m map[string]any) map[string]any {
		t.Helper()
		r, ok := m["result"].(map[string]any)
		if !ok {
			t.Fatalf("want a result: %v", m)
		}
		return r
	}
	refused := func(m map[string]any, words ...string) {
		t.Helper()
		for _, w := range words {
			if e, _ := m["error"].(map[string]any); e == nil || !strings.Contains(fmt.Sprint(e), w) {
				t.Fatalf("want refused %q: %v", w, m)
			}
		}
	}

	made := done(call(api, "teams.change", `"op":{"op":"make","name":"Core","agents":["api"]},"said":" the\n server "`))
	if made["said"] != "made Core with api" || made["change"] == nil {
		t.Fatalf("an agent makes a team at once: %v", made)
	}
	if listed, err := team.AllGroups(d); err != nil || len(listed[ws]) != 1 || made["team"] != float64(listed[ws][0].ID) {
		t.Fatalf("the team made is answered as listed: %v %v %v", made, listed, err)
	}
	done(call("", "teams.change", `"op":{"op":"move","agent":"ui","team":1}`))
	if same := done(call("", "teams.change", `"op":{"op":"move","agent":"ui","team":1}`)); same["change"] != nil {
		t.Fatalf("nothing to change: %v", same)
	}
	refused(call(stranger, "teams.change", `"op":{"op":"remove","team":1}`), "not_self")
	refused(call(stranger, "teams.undo", `"change":1`), "not_self")
	refused(call(stranger, "teams.changes", `"limit":5`), "not_self")
	refused(call("", "teams.change", `"op":{"op":"move","agent":"other/x","team":1}`), "state", "no agent of this workspace")
	refused(call("", "teams.change", `"op":{"op":"move","agent":"ui"}`), "bad_request", "null for none")
	refused(call("", "teams.change", `"op":{"op":"move","agent":"nobody","team":1}`), "bad_request", "nobody")
	refused(call("", "teams.change", `"op":{"op":"rename","name":"X"}`), "bad_request", "id")
	refused(call("", "teams.change", `"op":{"op":"lead"}`), "bad_request")
	refused(call("", "teams.undo", `"change":99`), "not_found")

	done(call("", "teams.change", `"op":{"op":"move","agent":"ui","team":null}`))
	refused(call(api, "teams.undo", `"change":2`), "state", "ui was moved")
	done(call(api, "teams.undo", `"change":3,"said":"it was right"`))
	list := done(call(api, "teams.changes", `"limit":50`))["changes"].([]any)
	last, first := list[0].(map[string]any), list[len(list)-1].(map[string]any)
	if len(list) != 4 || last["by"] != api || last["undoes"] != float64(3) || last["said"] != "it was right" || last["op"] != "undo" ||
		list[1].(map[string]any)["undone_by"] != last["id"] || first["said"] != "the server" || first["undoes"] != nil {
		t.Fatalf("history: %v", list)
	}
}
