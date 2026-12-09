package settingsreg

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"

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
	for _, q := range []string{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_a', 'p1', 'Studio Mac', 'h1', 1), ('dev_b', 'p1', 'laptop', 'h2', 1), " +
			"('dev_c', 'p1', 'Twin', 'h3', 1), ('dev_d', 'p1', 'Twin', 'h4', 1)",
		"INSERT INTO nodes(id, person, joined_at, last_seen, device) VALUES('n1', NULL, 1, 1, 'dev_a'), ('n2', NULL, 1, 1, 'dev_b'), " +
			"('n3', NULL, 1, 1, 'dev_c'), ('n4', NULL, 1, 1, 'dev_d'), ('n5', NULL, 1, 1, NULL)",
	} {
		if _, err := d.Exec(q); err != nil {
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
