package settingsreg

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// A device is named by the name a person sees (letters regardless of case), its id or its node id; any other name is refused with the
// names that would do, and a name two machines share with their ids.
func TestADeviceIsNamedAsAPersonSeesIt(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'Studio Mac', 'h1', 1), ('dev_b', 'p1', 'laptop', 'h2', 1), " +
			"('dev_c', 'p1', 'Twin', 'h3', 1), ('dev_d', 'p1', 'Twin', 'h4', 1)",
		"INSERT INTO nodes(id, person, joined_at, last_seen, device) VALUES('n1', NULL, 1, 1, 'dev_a'), ('n2', NULL, 1, 1, 'dev_b'), " +
			"('n3', NULL, 1, 1, 'dev_c'), ('n4', NULL, 1, 1, 'dev_d'), ('n5', NULL, 1, 1, NULL)",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	s := Source{DB: d, Home: home}
	for name, want := range map[string]string{"Studio Mac": "n1", "studio mac": "n1", "dev_b": "n2", "n2": "n2", "n5": "n5"} {
		if got, err := s.Target(Device, name); err != nil || got != want {
			t.Errorf("%q: %q %v, want %q", name, got, err, want)
		}
	}
	_, err = s.Target(Device, "Kitchen")
	var nf *NotFound
	if !errors.As(err, &nf) || !strings.HasSuffix(err.Error(), "(one of: laptop, Studio Mac, Twin)") {
		t.Fatalf("%v", err)
	}
	if _, err = s.Target(Device, "twin"); !errors.As(err, &nf) || !strings.HasPrefix(err.Error(), "2 devices are called twin: name one by its id (one of: dev_c, dev_d)") {
		t.Fatalf("a name two machines share: %v", err)
	}
}

// A machine lends while idle when it is the owner's and never when it is another person's, until its own value says otherwise; the
// cluster shares when busy.
func TestLendFollowsWhoseMachineItIsAndSharingIsBusy(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mina', 'member', 1)",
		"INSERT INTO nodes(id, person, joined_at, last_seen) VALUES('own', 1, 1, 1), ('mine', 2, 1, 1), ('kept', 2, 1, 1), ('bare', NULL, 1, 1)",
		"UPDATE nodes SET lend = 'always' WHERE id = 'kept'",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	def, _ := Lookup(LendKey)
	s := Source{DB: d, Home: home}
	for node, want := range map[string][3]any{"own": {LendIdle, LendIdle, false}, "bare": {LendIdle, LendIdle, false},
		"mine": {LendNever, LendNever, false}, "kept": {LendAlways, LendNever, true}, "gone": {LendIdle, LendIdle, false}} {
		it, err := s.Item(def, Device, node)
		if err != nil || it.Value != want[0] || it.Default != want[1] || it.Differs != want[2] {
			t.Errorf("%s: %v %v %v %v, want %v", node, it.Value, it.Default, it.Differs, err, want)
		}
		if lend, err := LendOf(d, node); lend != want[0] || err != nil {
			t.Errorf("%s: LendOf %v %v, want %v", node, lend, err, want[0])
		}
	}
	if _, why := def.Check(Device, "sometimes"); why == "" {
		t.Error("lend took a value it has not")
	}
	share, _ := Lookup("sharing")
	if it, err := s.Item(share, Cluster, ""); err != nil || it.Value != "busy" || it.Default != "busy" || it.Differs {
		t.Errorf("sharing: %+v %v", it, err)
	}
}
