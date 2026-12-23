package lifecycle

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/livetest"
)

// TestLiveACarriedChatResumesFromAnotherFolder is the fact carrying a person's chat on stands on: a chat copied into an account's config
// (placeSession, as a lead's launch does it) is resumed there by its id from a folder it never ran in, with its history.
// HANDLINE_LIVE=1 go test -run TestLiveACarriedChatResumesFromAnotherFolder -v ./scheduler/lifecycle
func TestLiveACarriedChatResumesFromAnotherFolder(t *testing.T) {
	acct := livetest.Pick(t)
	sid := liveSessionID()
	run := func(dir string, args ...string) string { return liveClaude(t, acct.ConfigDir, dir, args...) }
	ranIn := t.TempDir()
	run(ranIn, "--session-id", sid, "Remember the codeword CHARLIE-3. Reply with only: OK")
	files, _ := filepath.Glob(filepath.Join(acct.ConfigDir, "projects", "*", sid+".jsonl"))
	if len(files) != 1 {
		t.Fatalf("the chat is not under the account: %v", files)
	}
	// The person's own config holds the chat; the account's copy of it is taken away, so a resume finds only what the launch carries.
	own := t.TempDir()
	rel, _ := filepath.Rel(acct.ConfigDir, files[0])
	if err := copyFile(files[0], filepath.Join(own, rel)); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(files[0]); err != nil {
		t.Fatal(err)
	}
	dest, err := placeSession(own, filepath.Join(own, rel), acct.ConfigDir, sid)
	if err != nil || dest != files[0] {
		t.Fatalf("placed at %q: %v", dest, err)
	}
	got := run(t.TempDir(), "--resume", sid, "What is the codeword? Reply with only the codeword.")
	t.Logf("the resumed chat says %q", got)
	if !strings.Contains(got, "CHARLIE-3") {
		t.Fatalf("the carried chat did not resume with its history: %q", got)
	}
}
