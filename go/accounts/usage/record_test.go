package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func pct(n int) *int { return &n }

func readBack(t *testing.T, p string) map[string]any {
	t.Helper()
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	var v any
	if err := decodeNumbers(b, &v); err != nil {
		t.Fatal(err)
	}
	return v.(map[string]any)
}

func TestRecordKeepsWhatIsThereAndTakesAnEarlyResetInsideItsWindow(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	prev := `{"session_id":"s1","transcript_path":"/t","windows":[{"minutes":300,"used_percent":40,"resets_at":2000,"observed_at":1000},
	  {"minutes":10080,"used_percent":10,"resets_at":900,"observed_at":1000}]}`
	if err := os.WriteFile(p, []byte(prev), 0o644); err != nil {
		t.Fatal(err)
	}
	r := Reading{Account: "a", At: 1500, Windows: []ReadingWindow{{Minutes: 300, Pct: pct(35), Reset: 2000}, {Minutes: 10080, Pct: pct(3), Reset: 5000}}}
	if !RecordFile(p, r) {
		t.Fatal("not written")
	}
	got := readBack(t, p)
	if got["session_id"] != "s1" || got["transcript_path"] != "/t" || got["rl_source"] != "api" {
		t.Errorf("merge lost fields: %v", got)
	}
	ws := entries(got)
	if n, _ := isInt(ws[0]["used_percent"]); n != 35 {
		t.Errorf("an early reset with the same resets_at must be taken, got %v", ws[0]["used_percent"])
	}
	if n, _ := isInt(ws[1]["used_percent"]); n != 3 {
		t.Errorf("7d across a rollover must be replaced, got %v", ws[1]["used_percent"])
	}
	if n, _ := isInt(got["collected_at"]); n != 1500 {
		t.Errorf("collected_at = %v", got["collected_at"])
	}
}

func TestRecordDoesNotLetALateReadingUndoANewerOne(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	if err := os.WriteFile(p, []byte(`{"windows":[{"minutes":10080,"used_percent":60,"resets_at":9000,"observed_at":2000}]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	RecordFile(p, Reading{Account: "a", At: 1500, Windows: []ReadingWindow{{Minutes: 10080, Pct: pct(50), Reset: 9000}}})
	if n, _ := isInt(entries(readBack(t, p))[0]["used_percent"]); n != 60 {
		t.Errorf("a reading older than the held one lowered it to %v", n)
	}
}

func TestRecordKeepsUnknownAndUntouchedWindowsAsNull(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	if !RecordFile(p, Reading{Account: "a", At: 10, Windows: []ReadingWindow{{Minutes: 300}}}) {
		t.Fatal("not written")
	}
	e := entries(readBack(t, p))[0]
	if e["used_percent"] != nil || e["resets_at"] != nil {
		t.Errorf("unreported window must stay null: %v", e)
	}
}

func TestRecordDoesNotMakeAnAccountDirectory(t *testing.T) {
	if RecordFile(filepath.Join(t.TempDir(), "gone", "status.json"), Reading{Account: "a", At: 1}) {
		t.Error("wrote into a missing directory")
	}
	_ = json.Number("")
}

// Another machine's reading is taken only when newer than the one held: the newest of every machine's stands.
func TestRecordNewerTakesOnlyANewerReading(t *testing.T) {
	home := t.TempDir()
	path := paths.StatusFile(home, "a")
	os.MkdirAll(filepath.Dir(path), 0o755)
	at := func(when int64, p int) Reading {
		return Reading{Account: "a", At: when, Windows: []ReadingWindow{{Minutes: 300, Pct: pct(p), Reset: 9000}}}
	}
	if !RecordNewer(home, at(1000, 10)) || RecordNewer(home, at(1000, 20)) || RecordNewer(home, at(900, 30)) {
		t.Fatal("only a reading newer than the held one is written")
	}
	if !RecordNewer(home, at(1100, 40)) {
		t.Fatal("a newer one is")
	}
	if n, _ := isInt(entries(readBack(t, path))[0]["used_percent"]); n != 40 {
		t.Fatalf("held %d", n)
	}
}

// Of figures each machine keeps its own of, the ones the vendor gave last stand whatever order the readings come in; older ones only
// keep them fresh, and a window that ended since is empty.
func TestTheFiguresGivenLastStand(t *testing.T) {
	home := t.TempDir()
	p := paths.StatusFile(home, "cx")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	reading := func(at, said int64, short int, reset int64) Reading {
		return Reading{Account: "cx", At: at, Said: said, Windows: []ReadingWindow{{Minutes: 300, Pct: pct(short), Reset: reset}}}
	}
	for _, c := range []struct {
		what                  string
		record                func(string, Reading) bool
		r                     Reading
		written               bool
		collected, said, used int
	}{
		{"the first", Record, reading(1000, 500, 20, 4000), true, 1000, 500, 20},
		{"given later, read earlier", RecordNewer, reading(990, 900, 95, 4000), true, 1000, 900, 95},
		{"the same again", RecordNewer, reading(990, 900, 95, 4000), false, 1000, 900, 95},
		{"given earlier, read later", Record, reading(1100, 500, 20, 4000), true, 1100, 900, 95},
		{"given earlier, read past the reset", Record, reading(4000, 500, 20, 4000), true, 4000, 900, 0},
		{"given later, lower", Record, reading(4100, 4050, 3, 9000), true, 4100, 4050, 3},
		{"asked of the vendor", Record, reading(4200, 0, 7, 9000), true, 4200, 0, 7},
	} {
		if got := c.record(home, c.r); got != c.written {
			t.Fatalf("%s: written %v", c.what, got)
		}
		held := readBack(t, p)
		collected, _ := isInt(held["collected_at"])
		said, _ := isInt(held["said_at"])
		used, _ := isInt(entries(held)[0]["used_percent"])
		if collected != c.collected || said != c.said || used != c.used {
			t.Fatalf("%s: collected %d, said %d, used %d%%", c.what, collected, said, used)
		}
	}
}

func TestAWeekResetEarlyStartsAtTheReadingThatShowsIt(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	const reset = 500000
	read := func(at int64, used int, r int64) int64 {
		t.Helper()
		if !RecordFile(p, Reading{Account: "a", At: at, Windows: []ReadingWindow{{Minutes: 10080, Pct: pct(used), Reset: r}}}) {
			t.Fatal("not written")
		}
		return acctWindowOf(entries(readBack(t, p))[0]).Start
	}
	for _, c := range []struct {
		why   string
		at    int64
		used  int
		reset int64
		want  int64
	}{
		{"first reading", 1000, 60, reset, 0},
		{"a correction of under 5 points", 2000, 56, reset, 0},
		{"the reset time kept, a second apart", 3000, 0, reset + 1, 3000},
		{"a later reading", 4000, 10, reset, 3000},
		{"a late older reading", 3500, 1, reset, 3000},
		{"a late reading from before the reset", 2500, 60, reset, 3000},
		{"the reading after it", 4500, 12, reset, 3000},
		{"a moved reset time", 5000, 0, reset + WeekS, 0},
	} {
		if got := read(c.at, c.used, c.reset); got != c.want {
			t.Fatalf("%s: started_at %d, want %d", c.why, got, c.want)
		}
	}
}

func TestAFallStampedWithTheHeldReadingsSecondStartsTheWeek(t *testing.T) {
	p := filepath.Join(t.TempDir(), "status.json")
	for _, used := range []int{60, 0} {
		if !RecordFile(p, Reading{Account: "a", At: 1000, Windows: []ReadingWindow{{Minutes: 10080, Pct: pct(used), Reset: 500000}}}) {
			t.Fatal("not written")
		}
	}
	if got := acctWindowOf(entries(readBack(t, p))[0]).Start; got != 1000 {
		t.Fatalf("started_at %d, want 1000", got)
	}
}
