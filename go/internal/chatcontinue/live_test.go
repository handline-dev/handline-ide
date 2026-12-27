package chatcontinue

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/livetest"
	"github.com/handline/handline/go/internal/chats"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// TestLiveNoteFromARealChat writes the note from the shortest real chat of at least six messages this machine's person has, on a live
// account, and logs the record the agent would start from.
// HANDLINE_LIVE=1 go test -run TestLiveNoteFromARealChat -v ./internal/chatcontinue
func TestLiveNoteFromARealChat(t *testing.T) {
	cfg := livetest.Pick(t).ConfigDir
	path, err := exec.LookPath("claude")
	if err != nil {
		t.Fatal(err)
	}
	home, _ := os.UserHomeDir()
	roots := chats.RootsOf(home, filepath.Join(home, ".handline"), os.Getenv)
	var pick *chats.Chat
	list := roots.List("", time.Now().Add(-30*24*time.Hour), time.Time{}, "")
	for i, c := range list {
		if c.Messages >= 6 && (pick == nil || c.Messages < pick.Messages) {
			pick = &list[i]
		}
	}
	if pick == nil {
		t.Skip("no chat of six messages in the last 30 days")
	}
	r := newRig(t)
	r.Read = func(_, id string, page int) (Page, error) {
		got, err := roots.Read(id, page)
		return Page{ID: got.ID, Tool: got.Tool, Folder: got.Folder, Title: got.Title, Text: got.Text, Pages: got.Pages}, err
	}
	r.Model = func(string) (rulesfold.Model, bool) { return rulesfold.Claude(path, cfg, nil), true }
	res, ok, said, err := r.Continue("ann", pick.ID, "", askedByPerson)
	if err != nil || !ok || !res.Note {
		t.Fatalf("res %+v ok %v said %q err %v", res, ok, said, err)
	}
	t.Logf("chat %s (%s, %d messages)\n%s", pick.ID, pick.Tool, pick.Messages, record(t, r))
}
