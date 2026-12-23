package team

import (
	"maps"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

// The person who hires an agent or adds an account owns it; nobody named is the install's owner. An agent may not run on what another
// person added, and a removed person's agents run on nothing.
func TestAnAgentAndAnAccountAreKeptForWhoAddedThem(t *testing.T) {
	home, d := keptHome(t)
	t.Setenv("HANDLINE_AGENT", "")
	_, err := d.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	must(t, err)
	r := NewRoster(home)
	_, err = r.Register("shop/ui", RegisterOpts{})
	must(t, err)
	_, err = r.Register("shop/kims", RegisterOpts{Owner: "p2"})
	must(t, err)
	_, err = Accounts{Home: home}.Add("ours", "")
	must(t, err)
	_, err = Accounts{Home: home, Owner: "p2"}.Add("kims", "")
	must(t, err)
	owner := func(q sqltext.SQL, args ...any) string {
		var o string
		must(t, d.QueryRow(string(q), args...).Scan(&o))
		return o
	}
	if a, b := owner("SELECT owner FROM agents WHERE name = 'ui'"), owner("SELECT owner FROM agents WHERE name = 'kims'"); a != "p1" || b != "p2" {
		t.Fatalf("agents: %s %s", a, b)
	}
	if a, b := owner("SELECT owner FROM accounts WHERE name = 'ours'"), owner("SELECT owner FROM accounts WHERE name = 'kims'"); a != "p1" || b != "p2" {
		t.Fatalf("accounts: %s %s", a, b)
	}
	key := func(n string) string { return "a" + owner("SELECT CAST(id AS TEXT) FROM agents WHERE name = ?", n) }
	for agent, want := range map[string]map[string]bool{"ui": {"kims": true}, "kims": {"ours": true}} {
		got, err := OthersAccounts(d, key(agent))
		must(t, err)
		if !maps.Equal(got, want) {
			t.Errorf("%s: %v", agent, got)
		}
	}
	if got, err := AccountsOf(d, "p2"); err != nil || !maps.Equal(got, map[string]bool{"kims": true}) {
		t.Errorf("Kim's accounts: %v %v", got, err)
	}
	_, err = d.Exec("UPDATE people SET removed_at = 1 WHERE id = 2")
	must(t, err)
	if got, err := OthersAccounts(d, key("kims")); err != nil || !maps.Equal(got, map[string]bool{"ours": true, "kims": true}) {
		t.Errorf("a removed person's agent runs nowhere: %v %v", got, err)
	}
	if got, err := OthersAccounts(d, "p1"); err != nil || got != nil {
		t.Errorf("not an agent: %v %v", got, err)
	}
}
