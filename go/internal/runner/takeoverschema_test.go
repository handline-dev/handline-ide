package runner

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/store"
)

// A copy whose board is ahead of this code by a step that only added restores; one ahead by any other step does not, so a machine
// that could not open the board never becomes the main computer.
func TestATakeOverRefusesABoardThisCodeCannotOpen(t *testing.T) {
	for additive, opens := range map[int]bool{1: true, 0: false} {
		home := t.TempDir()
		t.Setenv("HANDLINE_HOME", home)
		t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
		t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
		board := filepath.Join(t.TempDir(), "board.sqlite")
		db, err := store.Open(board)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := db.Exec("INSERT INTO schema_version(version, name, applied_at, additive) VALUES(?, 'ahead', 0, ?)",
			store.LatestVersion()+1, additive); err != nil {
			t.Fatal(err)
		}
		copier, err := boardcopy.Start(board, boardcopy.Dir(home), "test")
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if _, err := copier.Synced(ctx); err != nil {
			t.Fatal(err)
		}
		if err := copier.Stop(); err != nil {
			t.Fatal(err)
		}
		db.Close()
		r := &Runner{cfg: Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Log: func(string, ...any) {}}}
		if err := joined.Keep(home, joined.Master{Token: "hld_x"}); err != nil {
			t.Fatal(err)
		}
		if _, err := joined.Step(home, joined.TakeOver, joined.With{}); err != nil {
			t.Fatal(err)
		}
		err = r.lead(boardcopy.Dir(home), joined.Master{}, joined.Promotion{Number: 2})
		if opens && err != nil || !opens && !errors.Is(err, store.ErrNewer) {
			t.Fatalf("a step ahead, additive %d: %v", additive, err)
		}
	}
}
