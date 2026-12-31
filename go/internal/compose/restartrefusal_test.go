package compose

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

func TestARefusedRestartOfAnOfflineMachineIsOnePlainLine(t *testing.T) {
	q, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	for _, statement := range []sqltext.SQL{"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_mini', 'p1', 'Mac mini', 'h', 1)",
		"INSERT INTO nodes(id, joined_at, device) VALUES('cbe5b4619359618b', 1, 'dev_mini')"} {
		if _, err := q.Exec(string(statement)); err != nil {
			t.Fatal(err)
		}
	}
	for said, want := range map[string]string{
		"it was closed but not started again - could not send the launch command: node cbe5b4619359618b is not linked to this main computer": "Mac mini is offline",
		"it is mid-handoff": "it is mid-handoff",
	} {
		if got := restartRefusal(q, said); got != want {
			t.Errorf("%q: %q, want %q", said, got, want)
		}
	}
}
