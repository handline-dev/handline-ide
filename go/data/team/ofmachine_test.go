package team

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

// A login Kim, a member, starts for her account on the owner's machine (or the master) makes a folder there for it, and the heartbeat's
// folder stays her account, not one made for the machine's person: only her agents run on it. An email already on the board keeps its
// account and owner; a folder no login made is the machine's person's, and with no person, nobody's.
func TestAFolderALoginMadeStaysTheAccountOfWhoAddedIt(t *testing.T) {
	home, d := keptHome(t)
	t.Setenv("HANDLINE_AGENT", "")
	_, err := d.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	must(t, err)
	r := NewRoster(home)
	_, err = r.Register("shop/ui", RegisterOpts{})
	must(t, err)
	_, err = r.Register("shop/kimbot", RegisterOpts{Owner: "p2"})
	must(t, err)
	dir, err := Accounts{Home: home}.Add("ours", "")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"emailAddress":"own@example.com"}}`), 0o644))
	_, err = Accounts{Home: home, Owner: "p2"}.Add("kims", "")
	must(t, err)
	_, err = Accounts{Home: home}.Add("spare", "")
	must(t, err)
	_, err = Accounts{Home: home, Owner: "p2"}.Add("cx", "codex")
	must(t, err)
	a := Accounts{Home: home}
	for _, c := range []struct {
		f    MachineFolder
		want string
	}{
		{MachineFolder{Email: "x@example.com", Folder: "spare", Person: ""}, ""},                           // a folder named as an account claims nothing
		{MachineFolder{Email: "kim@example.com", Folder: "kims", Person: "p1", LoginOf: "kims"}, "kims"},   // her login on the owner's machine
		{MachineFolder{Email: "kim@example.com", Folder: "kims", Person: ""}, "kims"},                      // her email is on the board now
		{MachineFolder{Email: "own@example.com", Folder: "kims", Person: "p1", LoginOf: "kims"}, "ours"},   // an email on the board keeps its account
		{MachineFolder{Email: "two@example.com", Folder: "kims", Person: "p1", LoginOf: "kims"}, "kims-2"}, // kims has an email now
		{MachineFolder{Vendor: "codex", Folder: "cx", Person: "p1", LoginOf: "cx"}, "cx"},                  // another vendor's login, with no email
		{MachineFolder{Vendor: "codex", Folder: "cx", Person: "p1"}, ""},                                   // no login made it
		{MachineFolder{Vendor: "codex", Folder: "kims", Person: "p1", LoginOf: "kims"}, ""},                // an account of another vendor
	} {
		got, err := a.OfMachine(c.f)
		if err != nil || got != c.want {
			t.Fatalf("%+v: %q, %v; want %q", c.f, got, err, c.want)
		}
	}
	owner := func(acct string) string {
		var o string
		must(t, d.QueryRow("SELECT owner FROM accounts WHERE name = ?", acct).Scan(&o))
		return o
	}
	if owner("kims") != "p2" || owner("kims-2") != "p1" || a.RecordedEmail("kims") != "kim@example.com" {
		t.Fatalf("kims is %s's with %q; kims-2 is %s's", owner("kims"), a.RecordedEmail("kims"), owner("kims-2"))
	}
	if a.LoggedIn("kims") {
		t.Fatal("a login on another machine logged kims in here")
	}
	key := func(n string) string { return paths.AgentKey(home, n) }
	for agent, want := range map[string]map[string]bool{"ui": {"cx": true, "kims": true}, "kimbot": {"ours": true, "kims-2": true, "spare": true}} {
		got, err := OthersAccounts(d, key(agent))
		must(t, err)
		if !maps.Equal(got, want) {
			t.Errorf("%s may not run on %v", agent, got)
		}
	}
}

// A runner logs out a folder a login its master started made, with the vendor's own logout whatever its login state reads, and deletes
// it; a folder gone, one no such login made, or an account of its own board is left.
func TestARunnerLogsOutAFolderItsMasterNames(t *testing.T) {
	home := t.TempDir()
	const marked, unmarked = true, false
	folder := func(name string, mark bool) string {
		cdir := filepath.Join(paths.AccountDir(home, name), ".claude")
		must(t, os.MkdirAll(cdir, 0o700))
		must(t, os.WriteFile(filepath.Join(cdir, ".credentials.json"), []byte("{}"), 0o600))
		if mark {
			must(t, os.WriteFile(filepath.Join(paths.AccountDir(home, name), MasterLoginMark), nil, 0o600))
		}
		return cdir
	}
	cdir, _ := folder("kims", marked), folder("theirs", unmarked)
	a := Accounts{Home: home}
	var ran []string
	run := func(argv []string, env map[string]string) int {
		ran = append(ran, env["CLAUDE_CONFIG_DIR"])
		os.Remove(filepath.Join(env["CLAUDE_CONFIG_DIR"], ".credentials.json")) // claude removes its own credential
		return 1
	}
	must(t, a.LogOutFolder("kims", run))
	if len(ran) != 1 || ran[0] != cdir {
		t.Fatalf("logouts: %v", ran)
	}
	if _, err := os.Stat(paths.AccountDir(home, "kims")); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
	for _, name := range []string{"kims", "theirs"} {
		if err := a.LogOutFolder(name, run); !errors.Is(err, ErrNotMasterLogin) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	if len(ran) != 1 || !a.LoggedIn("theirs") {
		t.Fatalf("a folder no master login made was logged out: %v", ran)
	}
	own, _ := keptHome(t)
	dir, err := Accounts{Home: own}.Add("mine", "")
	must(t, err)
	must(t, os.WriteFile(filepath.Join(filepath.Dir(dir), MasterLoginMark), nil, 0o600))
	if err := (Accounts{Home: own}).LogOutFolder("mine", run); !errors.Is(err, ErrNotMasterLogin) {
		t.Fatalf("a machine's own account: %v", err)
	}
	stuck := folder("stuck", marked)
	if err := a.LogOutFolder("stuck", func([]string, map[string]string) int { return 0 }); err == nil || !a.LoggedIn("stuck") {
		t.Fatalf("a logout that left %s logged in: %v", stuck, err)
	}
}
