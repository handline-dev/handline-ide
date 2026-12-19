package secrets

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
		if err := s.Set(e[0], e[1], e[2], e[3], ForSessions); err != nil {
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
	if err := s.Set(Agent, "a1", "TOKEN", "a2", ForSessions); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Values("a1", ""); v["TOKEN"] != "a2" {
		t.Fatalf("replace: %v", v)
	}
	if err := s.Remove(Agent, "a1", "TOKEN", ForSessions); err != nil {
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
		if err := s.Set(Cluster, "", name, "v", ForSessions); err == nil {
			t.Errorf("%q kept", name)
		}
	}
	if err := s.Set(Cluster, "", "OK", "", ForSessions); err == nil {
		t.Error("an empty value kept")
	}
	t.Setenv("HANDLINE_AGENT", "a1")
	if err := s.Set(Cluster, "", "TOKEN", "v", ForRuns); !errors.Is(err, protected.ErrNotTheFounder) {
		t.Fatalf("from an agent: %v", err)
	}
}

func TestASecretForRunsOnlyReachesNoSessionAndARunGetsItsFile(t *testing.T) {
	s := newStore(t)
	for _, e := range [][4]string{{Cluster, "", "KEY", "c"}, {Agent, "a1", "KEY", "a"}, {Agent, "a2", "KEY", "other"}} {
		if err := s.Set(e[0], e[1], e[2], e[3], ForRuns); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.Set(Cluster, "", "OPEN", "o", ForSessions); err != nil {
		t.Fatal(err)
	}
	if v, err := s.Values("a1", ""); err != nil || len(v) != 1 || v["OPEN"] != "o" {
		t.Fatalf("a session gets: %v %v", v, err)
	}
	if es, _ := s.For("a1", ""); len(es) != 1 {
		t.Fatalf("for sessions: %+v", es)
	}
	if es, _ := s.RunsFor("a1", ""); len(es) != 1 || !es[0].Runs || es[0].Scope != Agent {
		t.Fatalf("for runs: %+v", es)
	}
	files, notKept, err := s.RunFiles("a1", "", []string{"KEY"})
	if err != nil || notKept != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(files["KEY"]); err != nil || string(b) != "a" {
		t.Fatalf("a1's file: %q %v", b, err)
	}
	if files, _, _ := s.RunFiles("a9", "", []string{"KEY"}); filepath.Base(files["KEY"]) != "run.cluster.KEY" {
		t.Fatalf("a9's file: %v", files)
	}
	if files, notKept, err := s.RunFiles("a1", "", []string{"OPEN", "KEY", "GONE"}); err != nil || len(files) != 1 || !slices.Equal(notKept, []string{"GONE", "OPEN"}) {
		t.Fatalf("a session's secret named for a run: %v %v %v", files, notKept, err)
	}
	if err := s.Remove(Agent, "a1", "KEY", ForRuns); err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 3 {
		t.Fatalf("after remove: %+v", list)
	}
}

func TestSetAllKeepsAllOrNoneAndUndoPutsBackWhatWasThere(t *testing.T) {
	s := newStore(t)
	if err := s.Set(Agent, "a1", "OLD", "was", ForRuns); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SetAll(Agent, "a1", map[string]string{"NEW": "n", "bad-name": "v"}, ForRuns); !errors.Is(err, ErrBadName) {
		t.Fatalf("a bad name: %v", err)
	}
	if _, err := s.SetAll(Agent, "a1", map[string]string{"NEW": "n", "EMPTY": ""}, ForRuns); err == nil {
		t.Fatal("an empty value is kept")
	}
	if got, _ := s.RunsFor("a1", ""); len(got) != 1 || got[0].Name != "OLD" {
		t.Fatalf("a refused SetAll wrote: %+v", got)
	}
	undo, err := s.SetAll(Agent, "a1", map[string]string{"NEW": "n", "OLD": "now"}, ForRuns)
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := s.RunsFor("a1", ""); len(got) != 2 {
		t.Fatalf("kept: %+v", got)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	got, _ := s.RunsFor("a1", "")
	if len(got) != 1 || got[0].Name != "OLD" {
		t.Fatalf("undo: %+v", got)
	}
	if v, _ := s.P.Get(NS, "run.agent.a1.OLD"); v != "was" {
		t.Fatalf("undo left %q", v)
	}
}

func TestANameIsOneSecretPerOwnerSoSettingItInOneModeDropsTheOther(t *testing.T) {
	s := newStore(t)
	if err := s.Set(Agent, "a1", "KEY", "env", ForSessions); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(Agent, "a2", "KEY", "other agent", ForSessions); err != nil {
		t.Fatal(err)
	}
	if err := s.Set(Agent, "a1", "KEY", "run", ForRuns); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List()
	var mine []Entry
	for _, e := range list {
		if e.Target == "a1" {
			mine = append(mine, e)
		}
	}
	if len(mine) != 1 || !mine[0].Runs || len(list) != 2 {
		t.Fatalf("after a runs-only set: %+v", list)
	}
	undo, err := s.SetAll(Agent, "a1", map[string]string{"KEY": "env again"}, ForSessions)
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Values("a1", ""); v["KEY"] != "env again" {
		t.Fatalf("back to sessions: %v", v)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.P.Get(NS, "run.agent.a1.KEY"); v != "run" {
		t.Fatalf("undo left the runs-only one as %q", v)
	}
	if v, _ := s.Values("a1", ""); v["KEY"] != "" {
		t.Fatalf("undo kept the session one: %v", v)
	}
}

// SetMode moves a kept value to the other mode, leaving one secret of the name; already so changes nothing, and none kept is ErrNotKept.
func TestSetModeMovesTheKeptValueWithNoCopyLeft(t *testing.T) {
	s := newStore(t)
	if err := s.SetMode(Agent, "a1", "KEY", ForRuns); !errors.Is(err, ErrNotKept) {
		t.Fatalf("none kept: %v", err)
	}
	if err := s.Set(Agent, "a1", "KEY", "v1", ForSessions); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMode(Agent, "a1", "KEY", ForRuns); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.P.Get(NS, "run.agent.a1.KEY"); v != "v1" {
		t.Fatalf("the runs-only one: %q", v)
	}
	if list, _ := s.List(); len(list) != 1 || !list[0].Runs {
		t.Fatalf("after the move: %+v", list)
	}
	if err := s.SetMode(Agent, "a1", "KEY", ForRuns); err != nil {
		t.Fatalf("already runs only: %v", err)
	}
	if err := s.SetMode(Agent, "a1", "KEY", ForSessions); err != nil {
		t.Fatal(err)
	}
	if v, _ := s.Values("a1", ""); v["KEY"] != "v1" {
		t.Fatalf("back to sessions: %v", v)
	}
	if list, _ := s.List(); len(list) != 1 || list[0].Runs {
		t.Fatalf("after the move back: %+v", list)
	}
}

// A name kept in both modes, as before a name was one secret per owner, keeps the value of the mode asked for and loses the other.
func TestSetModeOnANameKeptInBothModesKeepsTheOneAskedFor(t *testing.T) {
	s := newStore(t)
	if err := s.P.Put(NS, "agent.a1.KEY", "env"); err != nil {
		t.Fatal(err)
	}
	if err := s.P.Put(NS, "run.agent.a1.KEY", "run"); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMode(Agent, "a1", "KEY", ForRuns); err != nil {
		t.Fatal(err)
	}
	list, _ := s.List()
	if v, _ := s.P.Get(NS, "run.agent.a1.KEY"); len(list) != 1 || !list[0].Runs || v != "run" {
		t.Fatalf("after runs only: %+v %q", list, v)
	}
}

// Change makes an answer's sets, removes and mode changes at once, one secret per name after; a mode of a name not kept fails it all,
// with nothing changed, and undo puts every file back.
func TestChangeSetsRemovesAndMovesAllOrNone(t *testing.T) {
	s := newStore(t)
	for f, v := range map[string]string{"agent.a1.OLD": "old", "agent.a1.MOVE": "move", "run.agent.a1.BACK": "back", "agent.a1.REPLACE": "r1"} {
		if err := s.P.Put(NS, f, v); err != nil {
			t.Fatal(err)
		}
	}
	files := func() map[string]string {
		out := map[string]string{}
		list, _ := s.List()
		for _, e := range list {
			f, _ := file(e.Scope, e.Target, e.Name, e.Runs)
			out[f], _ = s.P.Get(NS, f)
		}
		return out
	}
	start := files()
	if _, err := s.Change(Agent, "a1", map[string]string{"NEW": "n"}, ForRuns, []string{"OLD"}, map[string]bool{"NONE": true}); !errors.Is(err, ErrNotKept) {
		t.Fatalf("a mode of a name not kept: %v", err)
	}
	if got := files(); fmt.Sprint(got) != fmt.Sprint(start) {
		t.Fatalf("a failed change changed %v to %v", start, got)
	}
	if _, err := s.Change(Agent, "a1", map[string]string{"OLD": "x"}, ForRuns, []string{"OLD"}, nil); !errors.Is(err, ErrBadName) {
		t.Fatalf("a name twice: %v", err)
	}
	undo, err := s.Change(Agent, "a1", map[string]string{"NEW": "n", "REPLACE": "r2"}, ForRuns, []string{"OLD"}, map[string]bool{"MOVE": true, "BACK": false})
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"run.agent.a1.NEW": "n", "run.agent.a1.REPLACE": "r2", "run.agent.a1.MOVE": "move", "agent.a1.BACK": "back"}
	if got := files(); fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("after the change: %v", got)
	}
	if err := undo(); err != nil {
		t.Fatal(err)
	}
	if got := files(); fmt.Sprint(got) != fmt.Sprint(start) {
		t.Fatalf("after undo: %v, want %v", got, start)
	}
}
