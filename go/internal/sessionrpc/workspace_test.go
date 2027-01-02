package sessionrpc

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/testfiles"
	"github.com/handline/handline/go/kit/wslock"
	"github.com/handline/handline/go/scheduler/worktreesetup"
)

func TestWorkspaceCreateMakesItsLeadOnTheCheckoutTopAndStartsIt(t *testing.T) {
	r, sn, c := createRig(t)
	repo, err := filepath.EvalSymlinks(testfiles.GitCheckout(t)) // git names a checkout's top by its real path
	if err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(repo, "web")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	got := result(t, c.call("workspace.create", map[string]any{"name": "shop", "folder": sub, "request_id": rid("w1")}))
	if got["accepted"] != true || got["operation"] == nil || got["said"] != "done" {
		t.Fatalf("answered once the lead is up: %v", got)
	}
	startedByKey(t, r, "shop", repo) // the lead, on the checkout's top
	if team.NewRoster(r.e.Home).RepoOf("shop") != repo {
		t.Fatalf("the workspace's folder is the top of its checkout")
	}
	if text, err := team.RulesText(r.e.DB, "shop"); err != nil || text == "" {
		t.Fatalf("its rules are seeded: %q %v", text, err)
	}
	if last := sn.got[len(sn.got)-1]; last["kind"] != "workspace.create" || last["agent"] != "shop" || last["state"] != "done" {
		t.Fatalf("the operations topic tells it as workspace.create: %v", last)
	}
}

func TestWorkspaceCreateChoosesTheLeadsTool(t *testing.T) {
	for _, test := range []struct {
		name, account, wantVendor, wantPin string
		claudeReady, codexReady, onRunner  bool
	}{
		{name: "Codex only", codexReady: true, wantVendor: "codex", wantPin: "codex-seat"},
		{name: "Explicit signed out Codex", account: "codex-seat", claudeReady: true, wantVendor: "codex", wantPin: "codex-seat"},
		{name: "Both tools ready", claudeReady: true, codexReady: true, wantVendor: "claude"},
		{name: "Codex on the workspace's runner", claudeReady: true, onRunner: true, wantVendor: "codex", wantPin: "codex-seat"},
	} {
		t.Run(test.name, func(t *testing.T) {
			r, _, client := createRig(t)
			for name, vendor := range map[string]string{"claude-seat": "claude", "codex-seat": "codex"} {
				dir := teamtest.AccountDir(t, r.e.Home, name)
				if err := os.MkdirAll(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte(vendor), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			r.e.LeadLogins.Here = func(account string) (bool, bool) {
				return account == "claude-seat" && test.claudeReady || account == "codex-seat" && test.codexReady, true
			}
			repo, machine := testfiles.GitCheckout(t), ""
			if test.onRunner {
				repo, machine = "/srv/mini/code/shop", "mini"
				r.e.Machine = func(string) (projectdir.Remote, error) { return &remote{}, nil }
				r.e.LeadLogins.Runners = func() map[string][]string {
					return map[string][]string{"claude-seat": {"other"}, "codex-seat": {machine}}
				}
			}
			result(t, client.call("workspace.create", map[string]any{
				"name": "shop", "folder": repo, "machine": machine, "account": test.account, "request_id": rid("tool"),
			}))
			startedByKey(t, r, "shop", repo)
			settings, err := r.e.Roster.Read("shop")
			if err != nil {
				t.Fatal(err)
			}
			vendor, model, effort := team.Parts(settings)
			pin, _ := settings["account"].(string)
			wantModel, wantEffort := team.NewAgentDefaults(r.e.Home, test.wantVendor)
			if vendor != test.wantVendor || pin != test.wantPin || model != wantModel || effort != wantEffort {
				t.Fatalf("lead uses %q on %q with model %q and effort %q, want %q on %q with model %q and effort %q",
					vendor, pin, model, effort, test.wantVendor, test.wantPin, wantModel, wantEffort)
			}
		})
	}
}

func TestWorkspaceCreateRefusesAnotherPersonsAccount(t *testing.T) {
	r, _, client := createRig(t)
	dir := teamtest.AccountDir(t, r.e.Home, "other-seat")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := r.e.DB.Exec("UPDATE accounts SET owner = 'p2' WHERE name = ?", "other-seat"); err != nil {
		t.Fatal(err)
	}
	reply := client.call("workspace.create", map[string]any{"name": "shop", "account": "other-seat", "request_id": rid("foreign")})
	if refused(reply) != "role" || len(r.ctl.calls) != 0 {
		t.Fatalf("expected refusal before starting: %v", reply)
	}
}

// What can be told at once is refused before any operation starts.
func TestWorkspaceCreateRefusesBeforeAnyOperation(t *testing.T) {
	r, sn, c := createRig(t)
	plain := t.TempDir()
	cases := []struct {
		name, folder string
		check        func(map[string]any) bool
	}{
		{"shop.x", testfiles.GitCheckout(t), func(m map[string]any) bool { return badField(m) == "name" }},
		{"shop", filepath.Join(plain, "gone"), func(m map[string]any) bool {
			e, _ := m["error"].(map[string]any)
			return e["message"] != nil && refused(m) == "" && badField(m) == ""
		}},
		{"ann", "", func(m map[string]any) bool { return refused(m) == "state" }},
	}
	for i, tc := range cases {
		m := c.call("workspace.create", map[string]any{"name": tc.name, "folder": tc.folder, "request_id": rid("wr" + string(rune('a'+i)))})
		if !tc.check(m) {
			t.Errorf("%s on %s: %v", tc.name, tc.folder, m)
		}
	}
	if len(r.ctl.calls) != 0 || len(sn.got) != 0 {
		t.Fatalf("no operation started: %v %v", r.ctl.calls, sn.got)
	}
}

// While its workspace is being deleted, no agent is started or added there; a session there can still be stopped, which the delete may wait on.
func TestNothingStartsInAWorkspaceBeingDeleted(t *testing.T) {
	r, _, c := createRig(t)
	release, ok := wslock.Delete(r.e.Home, teamtest.WorkspaceKey(t, r.e.Home, "ann"))
	if !ok {
		t.Fatal("free")
	}
	defer release()
	annIn(t, r)
	if g := refused(c.call("session.start", map[string]any{"agent": "ann", "request_id": rid("x1")})); g != "state" {
		t.Errorf("session.start: gate %q", g)
	}
	if g := refused(c.call("agent.create", map[string]any{"workspace": "ann", "name": "new", "role": "r", "request_id": rid("x2")})); g != "state" {
		t.Errorf("agent.create: gate %q", g)
	}
	if len(r.ctl.calls) != 0 {
		t.Fatalf("%v", r.ctl.calls)
	}
	if m := c.call("session.stop", map[string]any{"agent": "ann", "mode": "close", "request_id": rid("x3")}); m["error"] != nil || len(r.ctl.calls) != 1 {
		t.Fatalf("session.stop: %v, %v", m, r.ctl.calls)
	}
}

// A plain folder is made a git checkout, as its lead can start only in one; a folder that cannot be one is refused before any operation.
func TestWorkspaceCreateOnAPlainFolder(t *testing.T) {
	r, sn, c := createRig(t)
	plain := t.TempDir()
	if err := os.WriteFile(filepath.Join(plain, "notes.md"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	result(t, c.call("workspace.create", map[string]any{"name": "notes", "folder": plain, "request_id": rid("wp")}))
	startedByKey(t, r, "notes", filepath.Clean(plain))
	if why := team.CheckoutProblem(plain); why != "" {
		t.Fatalf("the plain folder %s", why)
	}
	if res := gitrun.Run(plain, "ls-files"); res.Stdout != "notes.md\n" {
		t.Fatalf("its first commit holds what it held: %q", res.Stdout)
	}
	starts, told := len(r.ctl.calls), len(sn.got)
	broken := t.TempDir()
	if err := os.WriteFile(filepath.Join(broken, ".git"), []byte("gitdir: /nowhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "broken", "folder": broken, "request_id": rid("wb")}); refused(m) != "state" {
		t.Fatalf("a folder with a .git git cannot read: %v", m)
	}
	if b, err := os.ReadFile(filepath.Join(broken, ".git")); err != nil || string(b) != "gitdir: /nowhere\n" {
		t.Fatalf("its .git was changed: %q %v", b, err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "home", "folder": paths.UserHome(), "request_id": rid("wh")}); refused(m) != "state" {
		t.Fatalf("the home folder: %v", m)
	}
	if team.IsGit(paths.UserHome()) || len(r.ctl.calls) != starts || len(sn.got) != told {
		t.Fatalf("the home folder was made a checkout, or an operation started: %v %v", r.ctl.calls, sn.got)
	}
}

// With no folder the daemon makes ~/Handline/<name>; with no name the name comes from the folder, else "workspace", the first free.
func TestWorkspaceCreateFillsWhatIsLeftOut(t *testing.T) {
	r, _, c := createRig(t)
	result(t, c.call("workspace.create", map[string]any{"request_id": rid("wd1")}))
	made := filepath.Join(paths.Projects(), "workspace")
	startedByKey(t, r, "workspace", made)
	if why := team.CheckoutProblem(made); why != "" {
		t.Fatalf("the folder made %s", why)
	}
	if err := os.MkdirAll(filepath.Join(paths.Projects(), "workspace-2", "kept"), 0o755); err != nil {
		t.Fatal(err)
	}
	result(t, c.call("workspace.create", map[string]any{"name": "", "request_id": rid("wd2")}))
	startedByKey(t, r, "workspace-2", filepath.Join(paths.Projects(), "workspace-2-2")) // a folder there with files is passed over
	plain := filepath.Join(t.TempDir(), "My Notes")
	if err := os.Mkdir(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	result(t, c.call("workspace.create", map[string]any{"folder": plain, "request_id": rid("wd3")}))
	startedByKey(t, r, "my-notes", plain)
}

// A typed name the rules refuse makes no folder; a projects folder inside a git checkout is refused and leaves nothing behind.
func TestWorkspaceCreateMakesNoFolderItCannotUse(t *testing.T) {
	r, sn, c := createRig(t)
	if m := c.call("workspace.create", map[string]any{"name": "Shop", "request_id": rid("wn1")}); badField(m) != "name" {
		t.Fatalf("a name of the wrong shape: %v", m)
	}
	if _, err := os.Stat(filepath.Join(paths.Projects(), "Shop")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a folder was made for a refused name: %v", err)
	}
	if err := os.MkdirAll(paths.Projects(), 0o755); err != nil {
		t.Fatal(err)
	}
	if res := gitrun.Run(filepath.Dir(paths.Projects()), "init", "-q"); res.RC != 0 {
		t.Fatal(res.Stderr)
	}
	if m := c.call("workspace.create", map[string]any{"name": "notes", "request_id": rid("wn2")}); refused(m) != "state" {
		t.Fatalf("projects inside a checkout: %v", m)
	}
	if _, err := os.Stat(filepath.Join(paths.Projects(), "notes")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the folder made was left: %v", err)
	}
	if len(r.ctl.calls) != 0 || len(sn.got) != 0 {
		t.Fatalf("no operation started: %v %v", r.ctl.calls, sn.got)
	}
}

// A role and standing context given to workspace.create are the lead's before it starts, so its first session reads them; a bad one is
// refused before any operation starts, and without them the lead starts with the catalogue's lead role.
func TestWorkspaceCreateGivesItsLeadARoleBeforeItStarts(t *testing.T) {
	r, sn, c := createRig(t)
	for i, bad := range []map[string]any{{"role": "  "}, {"base": "a\x01b"}} {
		bad["name"], bad["folder"], bad["request_id"] = "shop", testfiles.GitCheckout(t), rid("wb"+string(rune('a'+i)))
		if m := c.call("workspace.create", bad); badField(m) == "" {
			t.Errorf("%v: %v", bad, m)
		}
	}
	if len(r.ctl.calls) != 0 || len(sn.got) != 0 {
		t.Fatalf("no operation started: %v %v", r.ctl.calls, sn.got)
	}
	r.ctl.hold, r.ctl.entered = make(chan struct{}), make(chan struct{}, 1)
	done := make(chan map[string]any, 1)
	go func() {
		done <- c.call("workspace.create", map[string]any{"name": "shop", "folder": testfiles.GitCheckout(t), "role": "You write the docs.",
			"base": "Keep it short.", "request_id": rid("wr")})
	}()
	select {
	case <-r.ctl.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the lead's start never came")
	}
	lead := paths.AgentKey(r.e.Home, "shop/coordinator")
	for part, want := range map[string]string{db.PartRole: "You write the docs.", db.PartBase: "Keep it short."} {
		if in, err := db.CurrentInstruction(r.e.DB, lead, part); err != nil || in == nil || in.Text != want {
			t.Errorf("the lead's %s as it starts: %+v %v", part, in, err)
		}
	}
	close(r.ctl.hold)
	result(t, <-done)

	r.ctl.hold, r.ctl.entered = nil, nil
	result(t, c.call("workspace.create", map[string]any{"name": "web", "folder": t.TempDir(), "request_id": rid("wn")}))
	job, ok := teamcatalogue.Shipped().Job("lead")
	in, err := db.CurrentInstruction(r.e.DB, paths.AgentKey(r.e.Home, "web/coordinator"), db.PartRole)
	if !ok || err != nil || in == nil || in.Actor != "Handline" || in.Text != "# web/coordinator\n\n"+job.Role {
		t.Fatalf("a lead made without a role has not the catalogue's lead role: %+v %v", in, err)
	}
}

// A first start whose lead failed to start can be tried again with the same name and folder; a workspace with another agent or a task in it
// is still refused as there already.
func TestWorkspaceCreateTriesAFailedFirstStartAgain(t *testing.T) {
	r, _, c := createRig(t)
	repo, err := filepath.EvalSymlinks(testfiles.GitCheckout(t))
	if err != nil {
		t.Fatal(err)
	}
	r.ctl.ok, r.ctl.said = false, "no account"
	if m := c.call("workspace.create", map[string]any{"name": "shop", "folder": repo, "request_id": rid("wf1")}); refused(m) != "state" {
		t.Fatalf("the first start fails: %v", m)
	}
	if _, err := r.e.Roster.Register("shop/helper", team.RegisterOpts{}); err != nil {
		t.Fatal(err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "shop", "folder": repo, "request_id": rid("wf3")}); refused(m) != "state" {
		t.Fatalf("a workspace with an agent is refused: %v", m)
	}
	if err := r.e.Roster.Remove("shop/helper"); err != nil {
		t.Fatal(err)
	}
	ws := teamtest.WorkspaceKey(t, r.e.Home, "shop")
	if _, err := r.e.DB.Exec("INSERT INTO tasks(title, owner, opened_by, created_at) VALUES('x', 'a999', ?, 0)", ws); err != nil {
		t.Fatal(err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "shop", "folder": repo, "request_id": rid("wf4")}); refused(m) != "state" {
		t.Fatalf("a workspace with a task is refused: %v", m)
	}
	if _, err := r.e.DB.Exec("DELETE FROM tasks"); err != nil {
		t.Fatal(err)
	}

	// A workspace made when its first agent was still called lead is tried again with the role given now.
	if _, err := r.e.DB.Exec("UPDATE agents SET name = 'lead' WHERE name = 'coordinator'"); err != nil {
		t.Fatal(err)
	}
	r.ctl.ok, r.ctl.said = true, "done"
	if got := result(t, c.call("workspace.create", map[string]any{"name": "shop", "role": "plans", "request_id": rid("wf5")})); got["said"] != "done" {
		t.Fatalf("the retry starts it on its folder: %v", got)
	}
	startedByKey(t, r, "shop", repo)
	var n int
	if err := r.e.DB.QueryRow("SELECT COUNT(*) FROM workspaces WHERE name = 'shop'").Scan(&n); err != nil || n != 1 {
		t.Fatalf("one workspace: %d %v", n, err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "shop", "folder": repo, "request_id": rid("wf6")}); refused(m) != "state" {
		t.Fatalf("a lead that started is not started twice: %v", m)
	}
}

// A name a workspace on another folder has is taken as name-2, then name-3; the same folder, or none given, is still refused.
func TestWorkspaceCreateNumbersANameAnotherFolderHas(t *testing.T) {
	r, sn, c := createRig(t)
	first := testfiles.GitCheckout(t)
	result(t, c.call("workspace.create", map[string]any{"name": "app", "folder": first, "request_id": rid("wa1")}))
	for i, want := range []string{"app-2", "app-3"} {
		result(t, c.call("workspace.create", map[string]any{"name": "app", "folder": testfiles.GitCheckout(t), "request_id": rid("wa" + string(rune('2'+i)))}))
		if last := sn.got[len(sn.got)-1]; last["agent"] != want || last["state"] != "done" {
			t.Fatalf("another folder takes %s: %v", want, last)
		}
	}
	top, err := filepath.EvalSymlinks(first)
	if err != nil {
		t.Fatal(err)
	}
	for _, folder := range []string{first, top, ""} {
		m := c.call("workspace.create", map[string]any{"name": "app", "folder": folder, "request_id": rid("wa-" + folder)})
		if e, _ := m["error"].(map[string]any); refused(m) != "state" || e["data"].(map[string]any)["operation"] != nil {
			t.Fatalf("folder %q is refused before any operation: %v", folder, m)
		}
	}
	var n int
	if err := r.e.DB.QueryRow("SELECT COUNT(*) FROM workspaces WHERE name LIKE 'app%'").Scan(&n); err != nil || n != 3 {
		t.Fatalf("three workspaces: %d %v", n, err)
	}
}

// workspace.create adds its other folders and keeps each folder's setup before the lead starts, so the lead's first worktree gets them; a
// setup repo.set would refuse fails the operation, naming its folder.
func TestWorkspaceCreateKeepsItsFoldersAndTheirSetupsBeforeTheLeadStarts(t *testing.T) {
	r, _, c := createRig(t)
	var repos []string
	for range 3 {
		repo, err := filepath.EvalSymlinks(testfiles.GitCheckout(t))
		if err != nil {
			t.Fatal(err)
		}
		repos = append(repos, repo)
	}
	if err := os.WriteFile(filepath.Join(repos[2], ".env"), []byte("KEY=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "shop", "folder": repos[0], "folders": []any{repos[1]},
		"setups": map[string]any{t.TempDir(): map[string]any{"script": "x"}}, "request_id": rid("wk0")}); badField(m) != "setups" {
		t.Fatalf("a setup for no folder of the call: %v", m)
	}

	r.ctl.hold, r.ctl.entered = make(chan struct{}), make(chan struct{}, 1)
	done := make(chan map[string]any, 1)
	go func() {
		done <- c.call("workspace.create", map[string]any{"name": "shop", "folder": repos[0], "folders": []any{repos[1], repos[2]},
			"setups":     map[string]any{repos[0]: map[string]any{"script": "pnpm install"}, repos[2]: map[string]any{"copy": []any{".env"}}},
			"request_id": rid("wk1")})
	}()
	select {
	case <-r.ctl.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the lead's start never came")
	}
	_, wsID, _ := actor.Parse(teamtest.WorkspaceKey(t, r.e.Home, "shop"))
	if fs, err := team.Folders(r.e.DB, wsID); err != nil || !slices.Equal(fs, repos) {
		t.Errorf("the workspace's folders as the lead starts: %v %v", fs, err)
	}
	st := protected.New(r.e.Home)
	if got := worktreesetup.Get(st, "", repos[0]); got.Script != "pnpm install" {
		t.Errorf("the first folder's setup: %+v", got)
	}
	wt := t.TempDir() // the lead's first worktree in the third folder, set up as a spawn sets one up
	worktreesetup.Run(repos[2], wt, worktreesetup.Get(st, "", repos[2]), time.Now(), time.Minute)
	if b, err := os.ReadFile(filepath.Join(wt, ".env")); err != nil || string(b) != "KEY=1\n" {
		t.Errorf("the lead's worktree gets the copy: %q %v", b, err)
	}
	close(r.ctl.hold)
	result(t, <-done)
	r.ctl.hold, r.ctl.entered = nil, nil

	other, err := filepath.EvalSymlinks(testfiles.GitCheckout(t))
	if err != nil {
		t.Fatal(err)
	}
	m := c.call("workspace.create", map[string]any{"name": "web", "folder": other,
		"setups": map[string]any{other: map[string]any{"copy": []any{"../x"}}}, "request_id": rid("wk2")})
	e, _ := m["error"].(map[string]any)
	if msg, _ := e["message"].(string); badField(m) != "setups" || !strings.Contains(msg, "the setup of "+other) {
		t.Fatalf("a setup repo.set would refuse is refused before anything is made, naming its folder: %v", m)
	}
	inside := filepath.Join(other, "web")
	if err := os.Mkdir(inside, 0o755); err != nil {
		t.Fatal(err)
	}
	if m := c.call("workspace.create", map[string]any{"name": "web", "folder": other, "folders": []any{inside},
		"request_id": rid("wk3")}); badField(m) != "folders" {
		t.Fatalf("a folder inside another of the call: %v", m)
	}
}

// A workspace made with a carry keeps the chats it names for its lead before the lead starts; a carry that names no chat the person has, none,
// too many or the wrong shape is refused before any operation starts.
func TestWorkspaceCreateKeepsTheChatsItsLeadCarriesOn(t *testing.T) {
	r, sn, c := createRig(t)
	userHome := t.TempDir()
	t.Setenv("HANDLINE_TEST_ROOT", userHome)
	testfiles.Write(t, filepath.Join(userHome, ".claude", "projects"), map[string]string{"-code-app/c1.jsonl": "{}\n", "-code-app/c2.jsonl": "{}\n"})
	for i, carry := range []any{
		"c1", map[string]any{"chats": []any{"c1"}}, map[string]any{"chats": []any{}, "team": true},
		map[string]any{"chats": []any{"nope"}, "team": true}, map[string]any{"chats": []any{"../c1"}, "team": true},
	} {
		m := c.call("workspace.create", map[string]any{"name": "shop", "folder": testfiles.GitCheckout(t), "carry": carry, "request_id": rid("wc" + string(rune('a'+i)))})
		if badField(m) != "carry" {
			t.Errorf("%v: %v", carry, m)
		}
	}
	if len(r.ctl.calls) != 0 || len(sn.got) != 0 {
		t.Fatalf("no operation started: %v %v", r.ctl.calls, sn.got)
	}
	result(t, c.call("workspace.create", map[string]any{"name": "shop", "folder": testfiles.GitCheckout(t), "request_id": rid("wd"),
		"carry": map[string]any{"chats": []any{"c2", "c1", "c2"}, "team": true}}))
	got, found, err := db.CarryOf(r.e.DB, paths.AgentKey(r.e.Home, "shop/coordinator"))
	if err != nil || !found || !got.Team || !slices.Equal(got.Chats, []string{"c2", "c1"}) {
		t.Fatalf("the lead's carry: %+v %v %v", got, found, err)
	}
}
