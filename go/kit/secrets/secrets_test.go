package secrets

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/protected"
)

func newStore(t *testing.T) Store {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	return New(filepath.Join(t.TempDir(), "home"))
}

func TestTheNarrowestSecretIsGivenAndAListHasNoValue(t *testing.T) {
	s := newStore(t)
	for _, e := range [][4]string{{Cluster, "", "TOKEN", "c"}, {Workspace, "3", "TOKEN", "w"}, {Agent, "a1", "TOKEN", "a"},
		{Cluster, "", "OTHER", "o"}, {Agent, "a2", "MINE", "m"}} {
		if err := s.Set(e[0], e[1], e[2], e[3]); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct{ agent, ws, want string }{{"a1", "3", "a"}, {"a9", "3", "w"}, {"a9", "", "c"}} {
		v, err := s.Values(c.agent, c.ws)
		if err != nil || v["TOKEN"] != c.want || v["OTHER"] != "o" || v["MINE"] != "" {
			t.Fatalf("%s in %q: %v %v", c.agent, c.ws, v, err)
		}
	}
	list, err := s.List()
	if err != nil || len(list) != 5 || list[0].SetAt == 0 {
		t.Fatalf("list: %+v %v", list, err)
	}
	if err := s.Set(Agent, "a1", "TOKEN", "a2"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Values("a1", ""); v["TOKEN"] != "a2" {
		t.Fatalf("replace: %v", v)
	}
	if err := s.Remove(Agent, "a1", "TOKEN"); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Values("a1", ""); v["TOKEN"] != "c" {
		t.Fatalf("remove: %v", v)
	}
	if st, err := os.Stat(s.Folder()); err != nil || st.Mode().Perm() != 0o700 {
		t.Fatalf("folder: %v %v", st, err)
	}
}

func TestAnAgentsSessionSetsNoSecretAndABadNameIsRefused(t *testing.T) {
	s := newStore(t)
	for _, name := range []string{"", "1A", "A-B", "HANDLINE_AGENT", "a.b"} {
		if err := s.Set(Cluster, "", name, "v"); err == nil {
			t.Errorf("%q kept", name)
		}
	}
	if err := s.Set(Cluster, "", "OK", ""); err == nil {
		t.Error("an empty value kept")
	}
	t.Setenv("HANDLINE_AGENT", "a1")
	if err := s.Set(Cluster, "", "TOKEN", "v"); !errors.Is(err, protected.ErrNotTheFounder) {
		t.Fatalf("from an agent: %v", err)
	}
}
