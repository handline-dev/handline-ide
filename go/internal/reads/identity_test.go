package reads

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestPeopleAndWorkspacesAreListedByKey(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if err := joined.KeepNodeID(e.Home, "m0"); err != nil {
		t.Fatal(err)
	}
	run(t, e, "INSERT INTO workspaces(id, name, folder, added_folders, created_at, machine) VALUES(5, 'shop', '/p', '[\"/q\"]', 0, 'm1')")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(7, 5, 'lead', 'p1', 0)")
	run(t, e, "UPDATE workspaces SET lead = 7 WHERE id = 5")
	// a seat (hired_from) never leads, and keys compare as numbers: a9 before a10
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(8, 5, 'lead-2', 'p1', 0, 7)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(10, 5, 'ui', 'p1', 0), (9, 5, 'api', 'p1', 0)")
	got := func(f func() (any, error)) string {
		v, err := f()
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at, icon, tint, machine) VALUES(6, 'lab', '', 0, 'rocket', 0, 'm0')")
	ws := got(func() (any, error) { return e.workspacesList(nil, nil) })
	// next_lead: the oldest agent there but the lead, who leads it once the lead is retired
	want := `{"key":"w5","lead":"a7","next_lead":"a9","name":"shop","folder":"/p","added_folders":["/q"],` +
		`"folders":[{"path":"/p","name":"p","git":false,"default":true},{"path":"/q","name":"q","git":false,"default":false}],"session_mode":"terminal","machine":"m1"}`
	// icon and tint only while set, a tint of 0 included
	lab := `{"key":"w6","lead":null,"next_lead":null,"name":"lab","folder":"","added_folders":[],"folders":[],"session_mode":"terminal","icon":"rocket","tint":0,` +
		`"machine":"m0"}`
	if !sameJSON(ws, `{"workspaces":[`+want+`,`+lab+`]}`) {
		t.Errorf("workspaces.list %s", ws)
	}
	people := got(func() (any, error) {
		return e.peopleList(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: "a7"}}, nil)
	})
	var p struct{ People []map[string]any }
	json.Unmarshal([]byte(people), &p)
	if len(p.People) == 0 || p.People[0]["key"] != "p1" || p.People[0]["role"] != "owner" || p.People[0]["handle"] != nil ||
		p.People[0]["here"] != false || p.People[0]["office"] != nil {
		t.Errorf("people.list %s", people)
	}
	// here and office are the tracker's; a removed person is never here
	run(t, e, "INSERT INTO people(id, display_name, role, created_at, removed_at, join_state) VALUES(2, 'Mia', 'member', 0, 1, 'removing')")
	e.Presence = func(string) (bool, string) { return true, "w5" }
	people = got(func() (any, error) {
		return e.peopleList(&rpc.Conn{Caller: rpc.Caller{Role: "agent", Kind: "agent", Key: "a7"}}, nil)
	})
	p.People = nil
	if err := json.Unmarshal([]byte(people), &p); err != nil {
		t.Fatal(err)
	}
	if len(p.People) != 2 || p.People[0]["here"] != true || p.People[0]["office"] != "w5" || p.People[1]["here"] != false || p.People[1]["office"] != nil {
		t.Errorf("people.list with presence %s", people)
	}
}

// A workspace carries its teams in their order and an agent its team, a seat its agent's; neither says a word of teams without one.
// A workspace carries the last move that is not dismissed, running or ended, with what is said of it, until the next one begins.
func TestAWorkspaceCarriesItsLastMoveUntilItIsDismissed(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(5, 'shop', '/p', 0, 'm1')")
	last := func() map[string]any {
		t.Helper()
		v, err := e.workspacesList(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		var out struct{ Workspaces []map[string]any }
		_ = json.Unmarshal(b, &out)
		a, _ := out.Workspaces[0]["last_action"].(map[string]any)
		return a
	}
	if last() != nil {
		t.Fatalf("a move before any: %v", last())
	}
	run(t, e, `INSERT INTO actions(id, kind, subject, state, stage, said, started_at, ended_at) VALUES(1, 'move', 'w5', 'failed', 'send', 'The move to Mac mini stopped at send, so shop stays on MacBook Air: no room left on the disk', 10, 20)`)
	got := last()
	if got["state"] != "failed" || got["stage"] != "send" || got["ended_at"] != float64(20) || got["said"] == "" {
		t.Fatalf("%v", got)
	}
	run(t, e, "UPDATE actions SET dismissed_at = 30")
	if last() != nil {
		t.Fatalf("a dismissed move is still shown: %v", last())
	}
}

func TestAWorkspaceCarriesItsTeamsAndAnAgentItsTeam(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0), (6, 'lab', '', 0)")
	run(t, e, "INSERT INTO agent_groups(id, workspace, name, place) VALUES(1, 5, 'Core', 2), (2, 5, 'App', 1)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, agent_group) VALUES(7, 5, 'lead', 'p1', 0, NULL), (8, 5, 'api', 'p1', 0, 1)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(9, 5, 'api-2', 'p1', 0, 'a8')")
	v, err := e.workspacesList(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	var got struct{ Workspaces []map[string]any }
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	teams, _ := json.Marshal(got.Workspaces[0]["groups"])
	if _, has := got.Workspaces[1]["groups"]; has || !sameJSON(string(teams), `[{"id":2,"name":"App"},{"id":1,"name":"Core"}]`) {
		t.Errorf("workspaces.list %s", b)
	}
	ids, err := Idents(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"a7": nil, "a8": int64(1), "a9": int64(1)} {
		view := map[string]any{}
		if WithIdent(view, key, ids); view["group"] != want {
			t.Errorf("%s is in group %v, want %v", key, view["group"], want)
		}
	}
}

func sameJSON(a, b string) bool {
	var x, y any
	json.Unmarshal([]byte(a), &x)
	json.Unmarshal([]byte(b), &y)
	x1, _ := json.Marshal(x)
	y1, _ := json.Marshal(y)
	return string(x1) == string(y1)
}

func TestWorkspaceRulesListsTheRulesInForceAndWhereEachComesFrom(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0)")
	run(t, e, `INSERT INTO workspace_settings(workspace, key, value, set_by, set_at) VALUES(0, 'agent_cap', '3', 'p1', 1), `+
		`(0, 'tools_deny', '["WebFetch"]', 'p1', 1), (5, 'agent_cap', '0', 'p1', 2)`)
	got := func(params map[string]any) string {
		v, err := e.workspaceRules(nil, params)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(v)
		return string(b)
	}
	shop := `{"rules":[{"key":"agent_cap","value":0,"on":false,"source":"workspace","set_by":"p1","set_at":2},` +
		`{"key":"tools_deny","value":["WebFetch"],"on":true,"source":"machine","set_by":"p1","set_at":1}],"limit_bytes":2048,"text_bytes":%d}`
	if s := got(map[string]any{"workspace": "shop"}); !sameJSON(s, fmt.Sprintf(shop, 0)) {
		t.Errorf("no standing context is no text: %s", s)
	}
	if _, err := db.SetInstruction(e.DB, "w5", db.PartRules, "Keep messages short. ", "p1", "", 1); err != nil {
		t.Fatal(err)
	}
	for _, ws := range []string{"shop", "w5"} {
		if s := got(map[string]any{"workspace": ws}); !sameJSON(s, fmt.Sprintf(shop, 20)) {
			t.Errorf("%s: %s", ws, s)
		}
	}
	if s := got(nil); !sameJSON(s, `{"rules":[{"key":"agent_cap","value":3,"on":true,"source":"machine","set_by":"p1","set_at":1},`+
		`{"key":"tools_deny","value":["WebFetch"],"on":true,"source":"machine","set_by":"p1","set_at":1}]}`) {
		t.Errorf("the machine's: %s", s)
	}
	if _, err := e.workspaceRules(nil, map[string]any{"workspace": "nope"}); err == nil {
		t.Error("an unknown workspace is not_found")
	}
}

func TestWorkspaceRulesFollowsAnAgentToItsWorkspace(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(5, 'shop', '', 0)")
	run(t, e, `INSERT INTO workspace_settings(workspace, key, value, set_by, set_at) VALUES(5, 'land_by', '"a8"', 'p1', 1)`)
	v, err := e.workspaceRules(nil, map[string]any{"agent": "nobody"})
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := json.Marshal(v); string(b) != `{"rules":[]}` {
		t.Errorf("an agent in no workspace gets the machine's: %s", b)
	}
}

// A seat's view names the agent it is of and, while it is at work, the task it was hired for.
func TestASeatsViewSaysTheTaskItIsAtWorkOn(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, added_folders, created_at) VALUES(5, 'shop', '/p', '[]', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from, hired_for) VALUES"+
		"(7, 5, 'ui', 'p1', 0, NULL, NULL), (8, 5, 'ui-2', 'p1', 0, 'a7', 12), (9, 5, 'ui-3', 'p1', 0, 'a7', NULL)")
	ids, err := Idents(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"a7": nil, "a8": int64(12), "a9": nil} {
		view := map[string]any{}
		WithIdent(view, key, ids)
		if view["hired_for"] != want {
			t.Fatalf("%s: hired_for %v, want %v", key, view["hired_for"], want)
		}
	}
}

// A view carries the agent's look once the daemon gave it one.
func TestAViewCarriesItsLook(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, added_folders, created_at) VALUES(5, 'shop', '/p', '[]', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, look) VALUES(7, 5, 'ui', 'p1', 0, 'hood/teal/navy'), (8, 5, 'api', 'p1', 0, NULL), (9, 5, 'web', 'p1', 0, 'hood/teal/navy/hoodie'), (10, 5, 'ops', 'p1', 0, 'hood/sun/navy/vest/fair'), (11, 5, 'qa', 'p1', 0, 'hood/teal/navy/fair')")
	ids, err := Idents(e.DB)
	if err != nil {
		t.Fatal(err)
	}
	for key, want := range map[string]any{"a7": map[string]any{"head": "hood", "top": "teal", "bottom": "navy"}, "a8": nil,
		"a9":  map[string]any{"head": "hood", "top": "teal", "bottom": "navy", "kind": "hoodie"},
		"a10": map[string]any{"head": "hood", "top": "sun", "bottom": "navy", "kind": "vest", "skin": "fair"},
		"a11": map[string]any{"head": "hood", "top": "teal", "bottom": "navy", "skin": "fair"}} {
		view := map[string]any{}
		WithIdent(view, key, ids)
		if !reflect.DeepEqual(view["look"], want) {
			t.Fatalf("%s: look %v, want %v", key, view["look"], want)
		}
	}
}

// A person's tools are the vendors of the accounts kept for them that are logged in; an account that needs its login does not count.
func TestPeopleListGivesEachPersonTheToolsTheyAreLoggedInTo(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0), (3, 'Lee', 'member', 0)")
	const loggedIn, neverLoggedIn = true, false
	add := func(name, vendor, owner string, loggedIn bool) {
		t.Helper()
		dir := teamtest.AccountDir(t, e.Home, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte(vendor), 0o644); err != nil {
			t.Fatal(err)
		}
		if loggedIn {
			if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte("{}"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		run(t, e, "INSERT INTO accounts(name, owner, created_at) VALUES(?, ?, 0) ON CONFLICT(name) DO UPDATE SET owner = excluded.owner", name, owner)
	}
	add("kim-claude", "claude", "p2", loggedIn)
	add("lee-claude", "claude", "p3", loggedIn)
	add("lee-claude-2", "claude", "p3", loggedIn)
	add("lee-codex", "codex", "p3", loggedIn)
	add("kim-codex", "codex", "p2", neverLoggedIn) // added, never logged in
	got, err := e.peopleList(&rpc.Conn{Caller: rpc.Caller{Role: "owner"}}, nil)
	if err != nil {
		t.Fatal(err)
	}
	tools := map[any]any{}
	for _, p := range got.(map[string]any)["people"].([]map[string]any) {
		tools[p["key"]] = fmt.Sprint(p["tools"])
	}
	if want := map[any]any{"p1": "[]", "p2": "[claude]", "p3": "[claude codex]"}; !reflect.DeepEqual(tools, want) {
		t.Errorf("tools %v, want %v", tools, want)
	}
}

// A move is under way as long as its action runs: the stage and its time are the action's, the counts the process's, and a board entry
// with no running action shows nothing.
func TestAWorkspaceIsMovingAsLongAsItsMoveActionRuns(t *testing.T) {
	e := testEnv(t)
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(5, 'shop', '/p', 0, 'm1'), (6, 'blog', '/b', 0, 'm1')")
	run(t, e, "INSERT INTO actions(kind, subject, state, stage, facts, started_at, stage_at) VALUES('move', 'w5', 'running', 'send', '{\"from\":\"m1\",\"to\":\"m2\"}', 100, 130)")
	moving := func(ws string) any {
		v, err := e.workspacesList(nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		for _, w := range v.(map[string]any)["workspaces"].([]any) {
			if w.(map[string]any)["name"] == ws {
				return w.(map[string]any)["moving"]
			}
		}
		t.Fatalf("no %s", ws)
		return nil
	}
	if got := moving("shop"); !sameJSON(mustJSON(t, got), `{"stage":"send","to":"m2","since":130,"done":0,"total":0,"waiting":[]}`) {
		t.Fatalf("no counts known here: %s", mustJSON(t, got))
	}
	movestate.Default.Begin(5, "m2", time.Unix(100, 0))
	movestate.Default.Stage(5, movestate.Send, time.Unix(130, 0))
	movestate.Default.Count(5, 3, 9)
	movestate.Default.Begin(6, "m2", time.Unix(100, 0))
	t.Cleanup(func() { movestate.Default.End(5); movestate.Default.End(6) })
	if got := moving("shop"); !sameJSON(mustJSON(t, got), `{"stage":"send","to":"m2","since":130,"done":3,"total":9,"waiting":[]}`) {
		t.Fatalf("counts of this process: %s", mustJSON(t, got))
	}
	if got := moving("blog"); got != nil {
		t.Fatalf("a board entry with no running action: %v", got)
	}
	run(t, e, "UPDATE actions SET state = 'failed', ended_at = 140")
	if got := moving("shop"); got != nil {
		t.Fatalf("an ended move still moving: %v", got)
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
