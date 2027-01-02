package proposalwrites

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/wslock"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// bobWithKid is the rig with bob.kid in bob's workspace, and the keys of both.
func bobWithKid(t *testing.T, r *rig) (bob, kid string) {
	t.Helper()
	if _, err := team.NewRoster(r.home).Register("bob/kid", team.RegisterOpts{Role: "r"}); err != nil {
		t.Fatal(err)
	}
	return r.who("bob"), r.who("bob/kid")
}

func workspaceCount(r *rig, name string) int {
	var n int
	r.db.QueryRow("SELECT COUNT(*) FROM workspaces WHERE name = ?", name).Scan(&n)
	return n
}

func TestWorkspaceSetRenamesOnlyAndItsAgentsFollow(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	ws := teamtest.WorkspaceKey(t, r.home, "bob")
	if m := r.call("workspace.set", `{"workspace":"`+ws+`","name":"shop","request_id":"s1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if r.who("shop") != bob || r.who("shop/kid") != kid || workspaceCount(r, "bob") != 0 {
		t.Fatalf("the agents keep their keys under the new name: %s %s", r.who("shop"), r.who("shop/kid"))
	}
	if r.who("bob/kid") == kid {
		t.Fatal("the old workspace/name no longer reaches the agent")
	}
	if m := r.call("workspace.set", `{"workspace":"shop","name":"shop","request_id":"s2"}`); m["result"] == nil {
		t.Fatalf("the same name is no change: %v", m)
	}
	for _, c := range []struct{ params, gate string }{
		{`{"workspace":"shop","name":"alice","request_id":"s3"}`, "state"}, // another workspace's name
		{`{"workspace":"shop","name":"Not ok","request_id":"s4"}`, "state"},
	} {
		if g := gate(r.call("workspace.set", c.params)); g != c.gate {
			t.Errorf("%s: gate %q", c.params, g)
		}
	}
	if m := r.call("workspace.set", `{"workspace":"nope","name":"x","request_id":"s5"}`); !strings.Contains(refusalOf(m), "no workspace nope") {
		t.Fatalf("%v", m)
	}
	if m := r.call("workspace.set", `{"workspace":"shop","request_id":"s6"}`); m["error"] == nil {
		t.Fatalf("a name is needed: %v", m)
	}
}

// workspace.set adds a folder and takes one away; a folder an agent works in stays.
func TestWorkspaceSetAddsAndTakesAFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	home, more := t.TempDir(), t.TempDir()
	r.db.Exec("UPDATE workspaces SET folder = ? WHERE name = 'bob'", home)
	if m := r.call("workspace.set", `{"workspace":"bob","add_folder":"`+more+`","request_id":"f1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if g := gate(r.call("workspace.set", `{"workspace":"bob","add_folder":"/nowhere/at/all","request_id":"f2"}`)); g != "state" {
		t.Fatalf("a folder that is not there: %q", g)
	}
	if err := team.NewRoster(r.home).SetKeys(kid, []yamlcompat.Pair{{Key: "repo", Val: more}}); err != nil {
		t.Fatal(err)
	}
	if g := gate(r.call("workspace.set", `{"workspace":"bob","remove_folder":"`+more+`","request_id":"f3"}`)); g != "state" {
		t.Fatalf("a folder an agent works in stays: %q", g)
	}
	team.NewRoster(r.home).SetKeys(kid, []yamlcompat.Pair{{Key: "repo", Val: home}})
	if m := r.call("workspace.set", `{"workspace":"bob","remove_folder":"`+more+`","request_id":"f4"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	var added string
	r.db.QueryRow("SELECT added_folders FROM workspaces WHERE name = 'bob'").Scan(&added)
	if added != "[]" {
		t.Fatalf("%s", added)
	}
}

func TestWorkspaceDeleteRetiresEveryAgentLeadLastAndLeavesTheProjectFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	project := t.TempDir()
	r.db.Exec("UPDATE workspaces SET folder = ? WHERE name = 'bob'", project)
	m := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`)
	res, _ := m["result"].(map[string]any)
	if res == nil || !strings.HasPrefix(res["said"].(string), "workspace bob is deleted") {
		t.Fatalf("%v", m)
	}
	everyone := paths.ListAgents(r.home)
	if slices.Contains(everyone, bob) || slices.Contains(everyone, kid) || workspaceCount(r, "bob") != 0 || !slices.Contains(everyone, r.who("alice")) {
		t.Fatalf("bob's agents and workspace are gone, alice stays: %v", everyone)
	}
	if _, err := os.Stat(project); err != nil {
		t.Fatal("the project folder is never touched:", err)
	}
	if again, _ := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`)["result"].(map[string]any); again == nil || again["replayed"] != true {
		t.Fatalf("a retry is the stored reply: %v", again)
	}
	gone := r.call("workspace.delete", `{"workspace":"bob","request_id":"d2"}`)
	if data, _ := gone["error"].(map[string]any)["data"].(map[string]any); data["gate"] != "settled" || data["reason"] != "no workspace bob here; nothing to remove" {
		t.Fatalf("a workspace already gone is settled: %v", gone)
	}
}

// A session at its prompt is closed and the workspace deleted; one in a turn is waited for, never cut.
func TestWorkspaceDeleteClosesASessionAtItsPromptAndWaitsForATurn(t *testing.T) {
	t.Parallel()
	for _, atPrompt := range []bool{true, false} {
		r := newRig(t)
		bob, kid := bobWithKid(t, r)
		var closed []string
		m := r.heldCall("workspace.delete", `{"workspace":"bob","request_id":"d1"}`, "bob/kid", func(sweep func(bool)) {
			if atPrompt {
				if err := r.e.SweepHeld(HeldPorts{Alive: func(a string) bool { return !slices.Contains(closed, a) }, Idle: func(string) bool { return true },
					Close: func(a string) (bool, string) { closed = append(closed, a); return true, "" },
					Start: func(a string) (bool, string) { t.Errorf("%s started again", a); return true, "" }}); err != nil {
					t.Error(err)
				}
			} else {
				sweep(false)
			}
			if workspaceCount(r, "bob") != 1 {
				t.Error("bob stays until no session of it runs")
			}
			sweep(true)
		})
		if res, _ := m["result"].(map[string]any); res == nil || !strings.HasPrefix(res["said"].(string), "workspace bob is deleted") {
			t.Fatalf("at prompt %v: the outcome: %v", atPrompt, m)
		}
		// bob had no session at the call and started during the wait: it is closed too.
		if atPrompt != slices.Equal(closed, []string{kid, bob}) {
			t.Fatalf("at prompt %v: closed %v", atPrompt, closed)
		}
		if workspaceCount(r, "bob") != 0 || slices.Contains(paths.ListAgents(r.home), kid) {
			t.Fatalf("at prompt %v: deleted: %v", atPrompt, paths.ListAgents(r.home))
		}
	}
}

// A turn that outlasts the limit refuses the delete, and nothing is deleted then or by a later sweep.
func TestWorkspaceDeleteWhoseTurnOutlastsTheLimitDeletesNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	r.e.Wait = 500 * time.Millisecond
	m := r.heldCall("workspace.delete", `{"workspace":"bob","request_id":"d1"}`, "bob/kid", func(sweep func(bool)) { sweep(false) })
	if gate(m) != "state" || !strings.Contains(refusalOf(m), "still in a turn, so nothing was deleted") {
		t.Fatalf("%v", m)
	}
	r.sweepNoneRunning()
	if everyone := paths.ListAgents(r.home); !slices.Contains(everyone, bob) || !slices.Contains(everyone, kid) || workspaceCount(r, "bob") != 1 {
		t.Fatalf("nothing was deleted: %v", everyone)
	}
}

// Nothing is deleted while one of its agents holds work with no answer for it.
func TestWorkspaceDeleteRefusesWithNothingDone(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	bobsWorktrees(t, r)
	if g := gate(r.call("workspace.delete", `{"workspace":"bob","request_id":"d2"}`)); g != "dirty" {
		t.Fatalf("work with no answer: gate %q", g)
	}
	if m := r.call("workspace.delete", `{"workspace":"bob","worktree":"keep","request_id":"d3"}`); m["error"] == nil || gate(m) != "" {
		t.Fatalf("keep would keep an agent: %v", m)
	}
	if everyone := paths.ListAgents(r.home); !slices.Contains(everyone, bob) || !slices.Contains(everyone, kid) {
		t.Fatalf("nothing was deleted: %v", everyone)
	}
}

// A worktree that cannot go refuses the delete before anything is removed; git failing part way puts back every retire before it.
func TestWorkspaceDeleteIsAllOrNothing(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	main, wt, git := bobsWorktrees(t, r)
	stays := func(why string) {
		t.Helper()
		if everyone := paths.ListAgents(r.home); !slices.Contains(everyone, bob) || !slices.Contains(everyone, kid) || workspaceCount(r, "bob") != 1 {
			t.Fatalf("%s: %v", why, everyone)
		}
		if _, err := os.Stat(paths.AgentDir(r.home, kid)); err != nil {
			t.Fatalf("%s: the kid's folder: %v", why, err)
		}
	}
	git(main, "worktree", "lock", wt["done"])
	if m := r.call("workspace.delete", `{"workspace":"bob","worktree":"save","request_id":"d1"}`); gate(m) != "worktree" || !strings.Contains(refusalOf(m), "Nothing was deleted") {
		t.Fatalf("a locked worktree: %v", m)
	}
	stays("refused before any removal")
	git(main, "worktree", "unlock", wt["done"])

	root := filepath.Dir(wt["done"]) // git cannot remove the lead's worktree once the delete is under way
	os.Chmod(root, 0o555)
	t.Cleanup(func() { os.Chmod(root, 0o755) })
	m := r.call("workspace.delete", `{"workspace":"bob","worktree":"save","request_id":"d2"}`)
	os.Chmod(root, 0o755)
	if msg := refusalOf(m); gate(m) != "state" || !strings.Contains(msg, "step 2 of 2") || !strings.Contains(msg, "Nothing was changed") {
		t.Fatalf("%v", m)
	}
	stays("the kid's retire was put back")
}

// While an agent is being created or started in the workspace, its delete is refused; while it is being deleted, they are.
func TestWorkspaceDeleteAndAStartInItExcludeEachOther(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	ws := teamtest.WorkspaceKey(t, r.home, "bob")
	release, ok := wslock.Use(r.home, ws)
	if !ok {
		t.Fatal("a fresh workspace is free")
	}
	if m := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`); gate(m) != "state" || !strings.Contains(refusalOf(m), "being created or started") {
		t.Fatalf("%v", m)
	}
	release()
	del, ok := wslock.Delete(r.home, ws)
	if !ok {
		t.Fatal("free once the start is done")
	}
	defer del()
	if _, ok := wslock.Use(r.home, ws); ok {
		t.Fatal("no start while it is deleted")
	}
}

// The dirty refusal lists every agent's held work, since the one answer is applied to all of them.
func TestWorkspaceDeleteListsEveryAgentsHeldWork(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	main, wt, git := bobsWorktrees(t, r)
	kidWt := filepath.Join(filepath.Dir(wt["done"]), "kid")
	git(main, "worktree", "add", "-q", "-b", "kid", kidWt)
	git(kidWt, "commit", "-q", "--allow-empty", "-m", "kid's work")
	r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'idle', 1, ?)", kid, "repo::"+kidWt)
	m := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`)
	e, _ := m["error"].(map[string]any)
	d, _ := e["data"].(map[string]any)
	list, _ := d["worktrees"].([]any)
	var got []string
	for _, h := range list {
		got = append(got, h.(map[string]any)["path"].(string))
	}
	if gate(m) != "dirty" || !slices.Contains(got, kidWt) || !slices.Contains(got, wt["ahead"]) {
		t.Fatalf("%v", m)
	}
}

// A rename that would change a name in use is refused: a session running, or an open proposal naming an agent as workspace/name.
func TestWorkspaceSetRenamesUnderARunningSessionButNotWhileAProposalNamesOne(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	kid := r.who("bob/kid")
	r.setLive("bob/kid", true) // its session goes on: the daemon names it by its process
	if m := r.call("workspace.set", `{"workspace":"bob","name":"shop","request_id":"s1"}`); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if r.who("shop/kid") != kid {
		t.Fatal("not renamed")
	}
	r.propose("0a01", "kind", "add", "agent", "shop/helper")
	if m := r.call("workspace.set", `{"workspace":"shop","name":"mart","request_id":"s2"}`); gate(m) != "state" || !strings.Contains(refusalOf(m), "names shop/helper") {
		t.Fatalf("%v", m)
	}
	if r.who("shop/kid") != kid {
		t.Fatal("renamed while a proposal names one of its agents")
	}
}

// A workspace's session mode is a setting an agent sets: how its sessions run unless an agent says; a mode it does not have is refused.
func TestSettingSetSetsAWorkspacesSessionMode(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	mode := func() (v string) {
		r.db.QueryRow("SELECT session_mode FROM workspaces WHERE name = 'bob'").Scan(&v)
		return v
	}
	if it := r.item("session_mode", settingsreg.Workspace, "bob"); it.Value != "chat" || it.Differs {
		t.Fatalf("the default: %+v", it)
	}
	accepted(t, r.settingSet("", `"key":"session_mode","workspace":"bob","value":"terminal"`, "m1"))
	if it := r.item("session_mode", settingsreg.Workspace, "bob"); mode() != "terminal" || !it.Differs || it.ChangedBy != actor.OwnerKey {
		t.Fatalf("%q %+v", mode(), it)
	}
	if d := errOf(t, r.settingSet("alice", `"key":"session_mode","workspace":"bob","value":"tty"`, "m2")); d["code"] != "bad_request" || mode() != "terminal" {
		t.Fatalf("%v %q", d, mode())
	}
	accepted(t, r.settingSet("", `"key":"session_mode","workspace":"bob","reset":true`, "m3"))
	if mode() != "chat" {
		t.Fatalf("reset: %q", mode())
	}
}

// A workspace's icon and tint are settings: set, the same again is no change, a bad one refused, and a reset draws its letter and key's
// colour again.
func TestSettingSetSetsAndClearsAWorkspacesIcon(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	look := func() (icon string, tint sql.NullInt64) {
		if err := r.db.QueryRow("SELECT icon, tint FROM workspaces WHERE name = 'bob'").Scan(&icon, &tint); err != nil {
			t.Fatal(err)
		}
		return icon, tint
	}
	accepted(t, r.settingSet("", `"key":"icon","workspace":"bob","value":"rocket"`, "i1"))
	accepted(t, r.settingSet("", `"key":"tint","workspace":"bob","value":3`, "i2"))
	if icon, tint := look(); icon != "rocket" || tint != (sql.NullInt64{Int64: 3, Valid: true}) {
		t.Fatalf("set: %q %v", icon, tint)
	}
	if m := r.settingSet("", `"key":"icon","workspace":"bob","value":"rocket"`, "i3"); !strings.Contains(fmt.Sprint(m["result"]), "so already") {
		t.Fatalf("the same icon is no change: %v", m)
	}
	img := "data:image/png;base64,iVBORw0KGgo="
	if m := r.settingSet("", `"key":"icon","workspace":"bob","value":"`+img+`"`, "i4"); !strings.Contains(fmt.Sprint(m["result"]), "an uploaded image") {
		t.Fatalf("image: %v", m)
	}
	if icon, _ := look(); icon != img {
		t.Fatalf("image kept: %q", icon)
	}
	big := `"key":"icon","value":"data:image/png;base64,` + strings.Repeat("A", team.WorkspaceImageMax) + `"`
	for i, bad := range []string{`"key":"icon","value":"Rocket"`, `"key":"icon","value":"a b"`, `"key":"icon","value":7`,
		`"key":"icon","value":"data:image/svg+xml;base64,AA=="`, `"key":"icon","value":"data:image/png;base64,<x>"`, big,
		`"key":"tint","value":6`, `"key":"tint","value":-1`, `"key":"tint","value":1.5`, `"key":"tint","value":"2"`} {
		if d := errOf(t, r.settingSet("alice", `"workspace":"bob",`+bad, fmt.Sprintf("b%d", i))); d["code"] != "bad_request" {
			t.Fatalf("%s: %v", bad, d)
		}
	}
	accepted(t, r.settingSet("", `"key":"icon","workspace":"bob","reset":true`, "i5"))
	accepted(t, r.settingSet("", `"key":"tint","workspace":"bob","reset":true`, "i6"))
	if icon, tint := look(); icon != "" || tint.Valid {
		t.Fatalf("cleared: %q %v", icon, tint)
	}
}

// A delete whose agent sits at its prompt (a Chat session never prompted) closes it and answers deleted within the call, with no tick.
func TestWorkspaceDeleteClosesAnIdleSessionWithinTheCall(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	const live = true
	r.setLive("bob/kid", live)
	var mu sync.Mutex
	var closed []string
	r.e.Held = func() (HeldPorts, bool) {
		return HeldPorts{
			Alive: func(a string) bool { mu.Lock(); defer mu.Unlock(); return a == kid && !slices.Contains(closed, a) },
			Idle:  func(string) bool { return true },
			Close: func(a string) (bool, string) {
				mu.Lock()
				defer mu.Unlock()
				closed = append(closed, a)
				return true, ""
			},
			Start: func(a string) (bool, string) { t.Errorf("%s started again", a); return true, "" },
		}, true
	}
	m := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`)
	if res, _ := m["result"].(map[string]any); res == nil || !strings.HasPrefix(res["said"].(string), "workspace bob is deleted") {
		t.Fatalf("%v", m)
	}
	if !slices.Equal(closed, []string{kid}) || workspaceCount(r, "bob") != 0 || slices.Contains(paths.ListAgents(r.home), bob) {
		t.Fatalf("closed %v, left %v", closed, paths.ListAgents(r.home))
	}
}

// A delete held by a busy session applies right after that agent's turn end is told, not at the call's next backoff step.
func TestAHeldDeleteAppliesOnTheTurnEndNotTheNextRetry(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	const live = true
	r.setLive("bob/kid", live)
	var mu sync.Mutex
	looks, busy, closed := 0, true, false
	r.e.Held = func() (HeldPorts, bool) {
		return HeldPorts{
			Alive: func(a string) bool { mu.Lock(); defer mu.Unlock(); return a == kid && !closed },
			Idle:  func(string) bool { mu.Lock(); defer mu.Unlock(); looks++; return !busy },
			Close: func(string) (bool, string) { mu.Lock(); defer mu.Unlock(); closed = true; return true, "" },
			Start: func(a string) (bool, string) { return true, "" },
		}, true
	}
	answered := make(chan map[string]any, 1)
	go func() { answered <- r.call("workspace.delete", `{"workspace":"bob","request_id":"d2"}`) }()
	// The third look is about 3 s in, and the backoff puts the next one 4 s after it.
	for deadline := time.Now().Add(time.Minute); ; time.Sleep(20 * time.Millisecond) {
		mu.Lock()
		n := looks
		mu.Unlock()
		if n >= 3 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("looked %d times", n)
		}
	}
	mu.Lock()
	busy = false
	mu.Unlock()
	TurnEnded(kid)
	select {
	case m := <-answered:
		if res, _ := m["result"].(map[string]any); res == nil || !strings.HasPrefix(res["said"].(string), "workspace bob is deleted") {
			t.Fatalf("%v", m)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("not applied on the turn end")
	}
}

// A held change given up because its caller left says so, not that the agent's turn ran too long.
func TestAHeldChangeWhoseCallerLeftSaysSo(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	prop, err := newProp("retire", r.who("bob"), "founder", "retired by the founder")
	if err != nil {
		t.Fatal(err)
	}
	if err := prop.move(eventAllow); err != nil {
		t.Fatal(err)
	}
	if err := r.e.hold(prop, []string{r.who("bob")}); err != nil {
		t.Fatal(err)
	}
	got, done := r.e.await(prop.id())
	defer done()
	left := make(chan struct{})
	close(left)
	if _, ended := r.e.waitHeld(prop.id(), got, left, time.Minute); ended {
		t.Fatal("nothing ended it")
	}
	r.e.Say.Wait()
	if told := strings.Join(r.told("bob"), "\n"); !strings.Contains(told, "the call that asked for it ended") || strings.Contains(told, "did not end the turn") {
		t.Fatalf("%s", told)
	}
}

// A workspace being moved takes no new folder, loses none and is not deleted until the move ends: the move read its folders at its start.
func TestWorkspaceFoldersAndDeleteAreRefusedWhileItMoves(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bob, kid := bobWithKid(t, r)
	moving := true
	r.e.Moving = func(int64) bool { return moving }
	more := t.TempDir()
	for _, call := range []string{
		`{"workspace":"bob","add_folder":"` + more + `","request_id":"m1"}`,
		`{"workspace":"bob","remove_folder":"` + more + `","request_id":"m2"}`,
	} {
		if m := r.call("workspace.set", call); gate(m) != "state" || !strings.Contains(refusalOf(m), "bob is moving to another machine") {
			t.Fatalf("%s: %v", call, m)
		}
	}
	if m := r.call("workspace.delete", `{"workspace":"bob","worktree":"save","request_id":"m3"}`); gate(m) != "state" || !strings.Contains(refusalOf(m), "bob is moving to another machine: delete it once the move has ended") {
		t.Fatalf("%v", m)
	}
	if m := r.call("workspace.set", `{"workspace":"bob","name":"robert","request_id":"m4"}`); m["error"] != nil {
		t.Fatalf("a rename touches no folder: %v", m)
	}
	if everyone := paths.ListAgents(r.home); !slices.Contains(everyone, bob) || !slices.Contains(everyone, kid) {
		t.Fatalf("nothing was deleted: %v", everyone)
	}
	moving = false
	if m := r.call("workspace.set", `{"workspace":"robert","add_folder":"`+more+`","request_id":"m5"}`); m["result"] == nil {
		t.Fatalf("after the move: %v", m)
	}
}

// With no board of its own, a workspace is moving while its move's action runs: that is the record, not a process's memory.
func TestAWorkspaceWithARunningMoveActionTakesNoNewFolder(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	bobWithKid(t, r)
	more := t.TempDir()
	call := `{"workspace":"bob","add_folder":"` + more + `","request_id":"m1"}`
	var ws int64
	if err := r.e.DB.QueryRow("SELECT id FROM workspaces WHERE name = 'bob'").Scan(&ws); err != nil {
		t.Fatal(err)
	}
	row, _, err := actions.Begin(r.e.DB, "move", actor.Key(actor.Workspace, ws), "", "wait", nil, 1)
	if err != nil {
		t.Fatal(err)
	}
	if m := r.call("workspace.set", call); gate(m) != "state" || !strings.Contains(refusalOf(m), "bob is moving to another machine") {
		t.Fatalf("%v", m)
	}
	if _, err := actions.End(r.e.DB, row.ID, actions.Failed, "The move stopped.", 2); err != nil {
		t.Fatal(err)
	}
	if m := r.call("workspace.set", call); m["error"] != nil {
		t.Fatalf("a move that ended holds nothing: %v", m)
	}
}

// seatsOf adds bob/kid's temp (bob/kid-2, at work on a task), a person's seat of it and a temp of that seat, each made after what it is a
// seat of: the retire of that one would take it along.
func seatsOf(t *testing.T, r *rig, kid string) (temp, person string) {
	t.Helper()
	if _, err := r.db.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	temp, err := team.NewSeat(r.db, kid, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := team.SetHiredFor(r.db, temp, 7); err != nil {
		t.Fatal(err)
	}
	if person, err = team.SeatFor(r.db, kid, "p2", 1); err != nil || person == kid {
		t.Fatalf("no person's seat: %s %v", person, err)
	}
	if _, err := team.NewSeat(r.db, person, 1); err != nil {
		t.Fatal(err)
	}
	return temp, person
}

// A workspace with seats is deleted: each seat goes by its own step before the agent it is a seat of, its held work asked about and
// saved, whether or not a session of it runs.
func TestWorkspaceDeleteTakesTheSeatsOfItsAgents(t *testing.T) {
	t.Parallel()
	for _, held := range []bool{false, true} {
		r := newRig(t)
		_, kid := bobWithKid(t, r)
		temp, _ := seatsOf(t, r, kid)
		main, wt, git := bobsWorktrees(t, r)
		seatWt := filepath.Join(filepath.Dir(wt["done"]), "seat")
		git(main, "worktree", "add", "-q", "-b", "seat", seatWt)
		git(seatWt, "commit", "-q", "--allow-empty", "-m", "the seat's work")
		if _, err := r.db.Exec("INSERT INTO agent_state(agent, state, updated, worktree) VALUES(?, 'idle', 1, ?)", temp, "repo::"+seatWt); err != nil {
			t.Fatal(err)
		}
		if m := r.call("workspace.delete", `{"workspace":"bob","request_id":"d1"}`); gate(m) != "dirty" || !strings.Contains(refusalOf(m), seatWt) {
			t.Fatalf("held %v: the seat's work is asked about: %v", held, m)
		}
		var m map[string]any
		params := `{"workspace":"bob","worktree":"save","request_id":"d2"}`
		if held {
			m = r.heldCall("workspace.delete", params, "bob/kid-2", func(sweep func(bool)) { sweep(true) })
		} else {
			m = r.call("workspace.delete", params)
		}
		if res, _ := m["result"].(map[string]any); res == nil || !strings.HasPrefix(res["said"].(string), "workspace bob is deleted") {
			t.Fatalf("held %v: %v", held, m)
		}
		if _, err := os.Stat(seatWt); !os.IsNotExist(err) || workspaceCount(r, "bob") != 0 {
			t.Fatalf("held %v: the seat's worktree and the workspace are gone: %v", held, err)
		}
		if !git(main, "rev-parse", "--verify", "-q", "refs/heads/seat") {
			t.Fatalf("held %v: the seat's branch stays", held)
		}
	}
}

// A team diff that retires an agent and then its seat applies.
func TestABundleRetiresAnAgentAndItsSeat(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	_, kid := bobWithKid(t, r)
	temp, _ := seatsOf(t, r, kid)
	p, id := r.propose("0b01", "kind", "bundle", "agent", "bob", "i0.kind", "retire", "i0.agent", "bob/kid", "i1.kind", "retire", "i1.agent", "bob/kid-2")
	if m := r.decide(id, "approve", p.subject(), "b1"); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if everyone := paths.ListAgents(r.home); slices.Contains(everyone, kid) || slices.Contains(everyone, temp) {
		t.Fatalf("both are retired: %v (%s)", everyone, r.state(p.id()))
	}
}
