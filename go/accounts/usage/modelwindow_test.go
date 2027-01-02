package usage

import (
	"os"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// An account whose Fable week is used up is no place for an agent that runs fable, and still one for an agent of another model.
func TestAModelsUsedUpWeekWallsOnlyAgentsOfThatModel(t *testing.T) {
	home := t.TempDir()
	if err := os.MkdirAll(teamtest.AccountDir(t, home, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	const at = 100000
	r := Reading{Account: "a", At: at, Windows: []ReadingWindow{{Minutes: 300, Pct: pct(10), Reset: at + 3600}, {Minutes: 10080, Pct: pct(20), Reset: at + 9000}},
		Models: []ModelWindow{{Name: "Fable", ReadingWindow: ReadingWindow{Minutes: 10080, Pct: pct(100), Reset: at + 5000}}}}
	if !Record(home, r) {
		t.Fatal("not recorded")
	}
	models := map[string]string{"f": "claude-fable-5-2", "o": "opus"}
	e := &Env{Home: home, Now: func() float64 { return at }, Metered: func(string) bool { return true },
		AgentConfig: func(agent string) (team.Config, error) { return team.Config{"model": models[agent]}, nil }}
	if adm := e.FitAdmission("a", "f", "claude", ""); adm.Fits {
		t.Errorf("fable agent fits: %+v", adm)
	}
	if adm := e.FitAdmission("a", "o", "claude", ""); !adm.Fits {
		t.Errorf("opus agent does not fit: %+v", adm)
	}
	if adm := e.FitAdmission("a", "o", "claude", "claude-fable-5-2"); adm.Fits {
		t.Errorf("chosen fable model fits on the used-up week: %+v", adm)
	}
	if adm := e.FitAdmission("a", "f", "claude", "opus"); !adm.Fits {
		t.Errorf("chosen opus model inherits fable's wall: %+v", adm)
	}
	if st := e.ReadAs("a", "f"); st.Long.Reset != at+5000 {
		t.Errorf("fable agent's week resets at %d", st.Long.Reset)
	}
}

// A model window only adds a wall: one past its reset does not hide the account's week, and one with room does not make an unknown week
// known. A model named with a context suffix is still of its family.
func TestAModelWindowOnlyAddsAWall(t *testing.T) {
	const at = 100000
	st := func(week *int, fable int, fableReset int64) *AccountStatus {
		collected := int64(at)
		return &AccountStatus{Exists: true, CollectedAt: &collected, Clock: func() float64 { return at },
			Long:   AcctWindow{Minutes: 10080, Pct: week, Reset: at + 9000, At: &collected, Readable: true},
			Models: []AcctWindow{{Name: "Fable", Minutes: 10080, Pct: pct(fable), Reset: fableReset, At: &collected, Readable: true}}}
	}
	if w := st(pct(100), 100, at-10).ForModel("fable").LongTrusted(); w == nil || *w != 100 {
		t.Errorf("an ended fable window hid the account's wall: %v", w)
	}
	if w := st(nil, 2, at+5000).ForModel("fable").LongTrusted(); w != nil {
		t.Errorf("a fable window with room made an unknown week %d", *w)
	}
	if w := st(nil, 100, at+5000).ForModel("fable").LongTrusted(); w == nil || *w != 100 {
		t.Errorf("a used-up fable window under an unknown week: %v", w)
	}
	if w := st(pct(20), 100, at+5000).ForModel("fable[1m]").LongTrusted(); w == nil || *w != 100 {
		t.Errorf("fable[1m] not of the Fable family: %v", w)
	}
}
