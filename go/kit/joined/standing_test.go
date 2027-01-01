package joined

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/protected"
)

func standingHome(t *testing.T) string {
	t.Helper()
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	t.Cleanup(func() {
		_ = Forget(home)
		_ = ForgetBoard(home)
		for _, name := range []string{standingName, ownName, removedName} {
			_ = protected.New(home).Delete(ns, name)
		}
	})
	return home
}

var master = Master{Addrs: []string{"master:1"}, Token: "hld_x", Device: "dev_1"}

// put leaves home in state, as the steps that lead there do.
func put(t *testing.T, home string, state State) {
	t.Helper()
	way := map[State][]Event{
		Main: nil, Stopping: {HandoverAsked}, LastCopy: {HandoverAsked, Stopped}, HandingOver: {HandoverAsked, Stopped, Copied},
		Checking: {HandoverAsked, Restarted}, Joined: nil, TakingOver: {TakeOver},
	}
	if state == Joined || state == TakingOver {
		if err := Keep(home, master); err != nil {
			t.Fatal(err)
		}
	}
	for _, event := range way[state] {
		if _, err := Step(home, event, With{}); err != nil {
			t.Fatal(err)
		}
	}
	if got := StandingOf(home).State; got != state {
		t.Fatalf("put %s: stands at %s", state, got)
	}
}

// Every state with every event is a step of the table or a refusal that leaves the state as it was.
func TestEveryStateAndEventIsAStepOrARefusal(t *testing.T) {
	for _, from := range States {
		for _, event := range Events {
			t.Run(fmt.Sprintf("%s %s", from, event), func(t *testing.T) {
				home := standingHome(t)
				put(t, home, from)
				want, ok := StepOf(from, event)
				got, err := Step(home, event, With{})
				if !ok {
					if !errors.Is(err, ErrNoStep) || StandingOf(home).State != from {
						t.Fatalf("not refused: %v, at %s", err, StandingOf(home).State)
					}
					return
				}
				if err != nil || got.State != want {
					t.Fatalf("stepped to %s, want %s: %v", got.State, want, err)
				}
			})
		}
	}
}

// Every state has a way out.
func TestEveryStateHasAWayOut(t *testing.T) {
	for _, from := range States {
		if !slices.ContainsFunc(Events, func(e Event) bool { to, ok := StepOf(from, e); return ok && to != from }) {
			t.Errorf("no way out of %s", from)
		}
	}
}

// A record cut off at any step goes on at the next start, and no home is left both the main computer and a runner.
func TestResumeGoesOnFromEachState(t *testing.T) {
	for state, want := range map[State]State{
		Main: Main, Stopping: Checking, LastCopy: Checking, HandingOver: Checking, Checking: Checking, Joined: Joined, TakingOver: Joined,
	} {
		t.Run(string(state), func(t *testing.T) {
			home := standingHome(t)
			put(t, home, state)
			if err := Resume(home); err != nil {
				t.Fatal(err)
			}
			if got := StandingOf(home).State; got != want {
				t.Fatalf("goes on at %s, want %s", got, want)
			}
		})
	}
}

// A stop between the step and what it does is finished at the next start: a main computer that was to join another does not start as
// the main one, and a restored copy is led.
func TestResumeFinishesWhatAStepWrote(t *testing.T) {
	t.Run("join", func(t *testing.T) {
		home := standingHome(t)
		if _, err := Step(home, NewerFound, With{Join: &master, SetAside: &SetAside{Since: 5, Master: 2}}); err != nil {
			t.Fatal(err)
		}
		if err := Resume(home); err != nil {
			t.Fatal(err)
		}
		m, ok := Of(home)
		aside, noted := SetAsideOf(home)
		if !ok || m.Token != master.Token || StandingOf(home).Join != nil || !noted || aside.Master != 2 {
			t.Fatalf("joined %v %v, set aside %v %+v", ok, m, noted, aside)
		}
	})
	t.Run("lead", func(t *testing.T) {
		home := standingHome(t)
		put(t, home, TakingOver)
		if _, err := Step(home, Restored, With{Lead: &Lead{Master: master, Promotion: Promotion{Number: 3, From: "n1"}}}); err != nil {
			t.Fatal(err)
		}
		if err := Resume(home); err != nil {
			t.Fatal(err)
		}
		p, ok := PromotionOf(home)
		if _, joinedStill := Of(home); joinedStill || StandingOf(home).State != Main || !ok || p.Number != 3 {
			t.Fatalf("stands %+v, promotion %v %+v", StandingOf(home), ok, p)
		}
		if err := Promoted(home); err != nil {
			t.Fatal(err)
		}
		if _, ok := PromotionOf(home); ok {
			t.Fatal("the promotion stayed")
		}
	})
}

// A take over that failed is kept until the main computer has it.
func TestAFailedTakeOverIsKeptUntilTold(t *testing.T) {
	home := standingHome(t)
	put(t, home, TakingOver)
	st, err := Step(home, Failed, With{Why: "the copy did not restore"})
	if err != nil || st.Untold == nil || st.Untold.Why != "the copy did not restore" {
		t.Fatalf("%+v %v", st, err)
	}
	if err := Told(home, st.Untold.At+1); err != nil || StandingOf(home).Untold == nil {
		t.Fatalf("another failure's word dropped it: %v", err)
	}
	if err := Told(home, st.Untold.At); err != nil || StandingOf(home).Untold != nil {
		t.Fatalf("not dropped: %v", err)
	}
}

// The drawing in docs/several-machines.md holds every step of the table and no other.
func TestTheDrawingIsTheTable(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "several-machines.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, drawing, ok := strings.Cut(string(doc), "stateDiagram-v2")
	if !ok {
		t.Fatal("no drawing")
	}
	drawing, _, _ = strings.Cut(drawing, "```")
	names := map[string]State{"Main": Main, "Stopping": Stopping, "LastCopy": LastCopy, "HandingOver": HandingOver,
		"Checking": Checking, "Joined": Joined, "TakingOver": TakingOver}
	var drawn []string
	for _, m := range regexp.MustCompile(`(\w+) --> (\w+): ([\w, ]+)`).FindAllStringSubmatch(drawing, -1) {
		for _, event := range strings.Split(m[3], ", ") {
			drawn = append(drawn, fmt.Sprintf("%s %s %s", names[m[1]], event, names[m[2]]))
		}
	}
	var table []string
	for at, to := range steps {
		table = append(table, fmt.Sprintf("%s %s %s", at.from, at.event, to))
	}
	slices.Sort(drawn)
	slices.Sort(table)
	if !slices.Equal(drawn, table) {
		t.Fatalf("drawn:\n%s\ntable:\n%s", strings.Join(drawn, "\n"), strings.Join(table, "\n"))
	}
}

// Nothing but this package writes where a computer stands: a write of the record's name elsewhere, or of the files that held its
// parts, is another writer.
func TestOnlyThisPackageWritesTheStanding(t *testing.T) {
	writes := regexp.MustCompile(`(Put|Delete|Update)\(\s*(joined\.NS|"master")\s*,\s*"standing"|promoted\.json|set-aside\.json`)
	modules := os.DirFS(filepath.Join("..", ".."))
	sources := 0
	err := fs.WalkDir(modules, ".", func(path string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") || strings.HasPrefix(path, "kit/joined/") {
			return err
		}
		sources++
		if src, err := fs.ReadFile(modules, path); err != nil {
			return err
		} else if writes.Match(src) {
			t.Errorf("%s writes where a computer stands", path)
		}
		return nil
	})
	if err != nil || sources == 0 {
		t.Fatal(sources, err)
	}
}
