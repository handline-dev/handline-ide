package handoff

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

func (w *world) archiveFiles(agent string) []string {
	w.t.Helper()
	files, _ := filepath.Glob(filepath.Join(paths.HandoffArchiveDir(w.Home, agent), "*.md"))
	return files
}

func TestAnAskedNoteIsArchivedByItsTimeAndSurvivesTheNextAsk(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); !asked || err != nil {
		t.Fatalf("ask: %v %v", asked, err)
	}
	w.writeNote("a", "deciding: X\nSlowed: hl task done refused twice (T1)\n")
	if _, err := w.Record("a", ""); err != nil {
		t.Fatal(err)
	}
	stamp := time.Unix(w.now, 0).Format(ArchiveLayout)
	files := w.archiveFiles("a")
	if len(files) != 1 || !strings.HasPrefix(filepath.Base(files[0]), stamp+"-") {
		t.Fatalf("archive name: %q", files)
	}
	first := files[0]
	body, err := os.ReadFile(first)
	if err != nil || !strings.Contains(string(body), "  Slowed: hl task done refused twice (T1)") || !strings.Contains(string(body), "# handoff · a") {
		t.Fatalf("the record is archived as handed, by its time: %v\n%s", err, body)
	}
	record, _ := db.GetHandoff(w.DB, "a")
	if err := w.Archive("a", record); err != nil || len(w.archiveFiles("a")) != 1 {
		t.Fatalf("archive retry: %v", err)
	}

	w.now += 3600
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); !asked || err != nil {
		t.Fatalf("second ask: %v %v", asked, err)
	}
	if _, err := os.Stat(first); err != nil {
		t.Fatal("the next ask removed the archived record")
	}
	w.writeNote("a", "Slowed: none\n")
	if _, err := w.Record("a", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Record("a", ""); err != nil { // no note this time: nothing to archive
		t.Fatal(err)
	}
	if got := w.archiveFiles("a"); len(got) != 2 {
		t.Fatalf("one file per record with a note: %q", got)
	}
}

func TestArchiveFailureDoesNotLoseTheHandoff(t *testing.T) {
	w := newWorld(t)
	w.agent("a", "IDLE", "alpha", "")
	w.telling.accept = true
	w.event("a", "Stop", "")
	if asked, err := w.Ask("a", "close"); err != nil || !asked {
		t.Fatalf("ask: %v %v", asked, err)
	}
	w.writeNote("a", "keep this note")
	dir := paths.HandoffArchiveDir(w.Home, "a")
	if err := os.WriteFile(dir, []byte("not a directory"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Record("a", ""); err != nil {
		t.Fatal(err)
	}
	record, err := db.GetHandoff(w.DB, "a")
	if err != nil || NoteOf(record) != "keep this note" {
		t.Fatalf("record %q: %v", record, err)
	}
}

func TestSlowedLinesComeFromEveryAgentNewestFirstWithoutNone(t *testing.T) {
	home := t.TempDir()
	write := func(agent string, at time.Time, text string) {
		dir := paths.HandoffArchiveDir(home, agent)
		os.MkdirAll(dir, 0o755)
		if err := os.WriteFile(filepath.Join(dir, at.Format(ArchiveLayout)+".md"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	write("a", now.Add(-2*time.Hour), "written by the agent just before the close:\n  Slowed: check.sh ran twice (10 min)\n  Slowed: none\n")
	write("b", now.Add(-time.Hour), "  Slowed: check.sh ran twice (10 min)\n  slowed: lower case is not the prefix\n")
	write("b", now.Add(-10*24*time.Hour), "  Slowed: too old for the span\n")
	write("c", now.Add(-time.Hour), "  Slowed: none.\n")

	got, err := SlowedLines(home, "", now.Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range got {
		lines = append(lines, s.Agent+" "+s.Line)
	}
	want := []string{"b Slowed: check.sh ran twice (10 min)", "a Slowed: check.sh ran twice (10 min)"}
	if strings.Join(lines, "\n") != strings.Join(want, "\n") {
		t.Fatalf("got\n%s", strings.Join(lines, "\n"))
	}
	if only, _ := SlowedLines(home, "a", now.Add(-7*24*time.Hour)); len(only) != 1 || only[0].Agent != "a" {
		t.Fatalf("--agent: %v", only)
	}
}

func TestEveryRegisteredAgentsArchiveIsReadUnderItsNameAndSwept(t *testing.T) {
	w := newWorld(t)
	w.exec("INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)")
	w.exec("INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'ann', 'p1', 0), (2, 1, 'bob', 'p1', 0)")
	now := time.Now()
	var old []string
	for i, key := range []string{"a1", "a2"} {
		dir := filepath.Join(w.Home, "agents", key, "handoffs")
		os.MkdirAll(dir, 0o755)
		at := now.Add(-time.Duration(i+1) * time.Hour)
		os.WriteFile(filepath.Join(dir, at.Format(ArchiveLayout)+".md"), []byte("Slowed: "+key+"\n"), 0o644)
		stale := filepath.Join(dir, now.Add(-91*24*time.Hour).Format(ArchiveLayout)+".md")
		os.WriteFile(stale, []byte("Slowed: stale\n"), 0o644)
		old = append(old, stale)
	}
	got, err := SlowedLines(w.Home, "*", now.Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range got {
		lines = append(lines, s.Agent+" "+s.Line)
	}
	if strings.Join(lines, ",") != "ann Slowed: a1,bob Slowed: a2" {
		t.Fatalf("%q", lines)
	}
	if err := SweepArchive(w.Home, now); err != nil {
		t.Fatal(err)
	}
	for _, f := range old {
		if _, err := os.Stat(f); !os.IsNotExist(err) {
			t.Errorf("%s stayed past 90 days", f)
		}
	}
}

func TestTheSweepRemovesOnlyRecordsOlderThanNinetyDays(t *testing.T) {
	home := t.TempDir()
	dir := paths.HandoffArchiveDir(home, "a")
	os.MkdirAll(dir, 0o755)
	now := time.Now()
	old := filepath.Join(dir, now.Add(-91*24*time.Hour).Format(ArchiveLayout)+".md")
	recent := filepath.Join(dir, now.Add(-89*24*time.Hour).Format(ArchiveLayout)+".md")
	for _, f := range []string{old, recent} {
		os.WriteFile(f, []byte("x\n"), 0o644)
	}
	if err := SweepArchive(home, now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Error("a record past 90 days stayed")
	}
	if _, err := os.Stat(recent); err != nil {
		t.Error("a record inside 90 days went")
	}
}
