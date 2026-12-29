package settingsreg

import (
	"errors"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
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

// A machine shares with nobody, the owner's included, until its own value says otherwise; the
// cluster shares when busy.
func TestShareFollowsWhoseMachineItIsAndSharingIsBusy(t *testing.T) {
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	for _, q := range []sqltext.SQL{
		"INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mina', 'member', 1)",
		"INSERT INTO nodes(id, person, joined_at, last_seen) VALUES('own', 1, 1, 1), ('mine', 2, 1, 1), ('kept', 2, 1, 1), ('bare', NULL, 1, 1)",
		"UPDATE nodes SET share = 'people', share_with = '[\"p1\"]' WHERE id = 'kept'",
	} {
		if _, err := d.Exec(string(q)); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	def, _ := Lookup(ShareKey)
	s := Source{DB: d, Home: home}
	for node, want := range map[string][3]any{"own": {ShareOff, ShareOff, false}, "bare": {ShareOff, ShareOff, false},
		"mine": {ShareOff, ShareOff, false}, "kept": {SharePeople, ShareOff, true}, "gone": {ShareOff, ShareOff, false}} {
		it, err := s.Item(def, Device, node)
		if err != nil || it.Value != want[0] || it.Default != want[1] || it.Differs != want[2] {
			t.Errorf("%s: %v %v %v %v, want %v", node, it.Value, it.Default, it.Differs, err, want)
		}
		if share, err := ShareOf(home, d, node); share.Mode != ShareOff || err != nil {
			t.Errorf("%s: ShareOf %v %v with no approval, want off", node, share, err)
		}
	}
	if _, why := def.Check(Device, "sometimes"); why == "" {
		t.Error("share took a value it has not")
	}
	with, _ := Lookup(ShareWithKey)
	if it, err := s.Item(with, Device, "kept"); err != nil || !Same(it.Value, []string{"p1"}) {
		t.Errorf("share_with: %+v %v", it, err)
	}
	// Its own value takes effect once an owner approved it, for the person it was approved as.
	approve := func(node, person string) {
		t.Helper()
		if _, err := owners.KeepShare(protected.New(home), node, owners.ShareRecord{Person: person, State: owners.ShareApproved, By: "p1", At: 1}); err != nil {
			t.Fatal(err)
		}
	}
	approve("kept", "p3")
	if other, _ := ShareOf(home, d, "kept"); other.Mode != ShareOff {
		t.Errorf("an approval of another person's device: %+v", other)
	}
	if _, err := owners.EndShare(protected.New(home), "kept"); err != nil {
		t.Fatal(err)
	}
	approve("kept", "p2")
	// The main computer takes nobody else's work until its own person shares it.
	if main, err := ShareOf(home, d, joined.NodeIDOf(home)); main.Mode != ShareOff || err != nil {
		t.Errorf("the main computer: %+v %v", main, err)
	}
	if kept, _ := ShareOf(home, d, "kept"); !kept.Allows("p1") || kept.Allows("p3") || !kept.Allows("p2") {
		t.Errorf("kept shares with its person and the people it names: %+v", kept)
	}
	if _, why := with.Check(Device, []any{"x1"}); why == "" {
		t.Error("share_with took a key that is no person's")
	}
	share, _ := Lookup("sharing")
	if it, err := s.Item(share, Cluster, ""); err != nil || it.Value != "busy" || it.Default != "busy" || it.Differs {
		t.Errorf("sharing: %+v %v", it, err)
	}
}
