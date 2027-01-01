package runner

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
)

type recordTerm struct{ *fakeTerm }

func (recordTerm) PanePid(string) int { return os.Getpid() }

const liveProcess = true

func TestSavedSessionRecordRestoresAndRereadsTheTurnUntilAHook(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home, folder := t.TempDir(), t.TempDir()
	dir := filepath.Join(home, "accounts", "account", ".claude", "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, fmt.Sprintf("%d.json", os.Getpid()))
	write := func(status string) {
		t.Helper()
		data, err := json.Marshal(map[string]any{"cwd": folder, "sessionId": "session", "status": status, "updatedAt": time.Now().UnixMilli()})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	saved := map[string]session{"agent": {Handle: "pane", Pid: os.Getpid(), Folder: folder}}
	r := &Runner{cfg: Config{Home: home, AccountsHome: home, Term: recordTerm{&fakeTerm{}}}, sessions: saved, turns: &turns.Tracker{}}
	now := time.Now()
	write("busy")
	r.recoverSavedTurns(saved, now)
	if got := r.turns.State("agent"); got != turns.Working {
		t.Fatalf("busy record: %v", got)
	}
	write("idle")
	r.recoverSavedTurns(saved, now)
	if got := r.turns.State("agent"); got != turns.Unknown {
		t.Fatalf("new idle record: %v", got)
	}
	r.recoverSavedTurns(saved, now.Add(11*time.Second))
	if got := r.turns.State("agent"); got != turns.Idle || r.turns.ViewOf("agent").BgKnown {
		t.Fatalf("settled record: %v", got)
	}
	data, err := json.Marshal(map[string]any{"cwd": folder, "sessionId": "replacement", "status": "idle", "updatedAt": time.Now().UnixMilli()})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	r.recoverSavedTurns(saved, now.Add(12*time.Second))
	if got := r.turns.State("agent"); got != turns.Unknown {
		t.Fatalf("replacement inherited the old idle timer: %v", got)
	}
	r.turns.Hook("agent", "UserPromptSubmit", map[string]any{}, 1)
	r.recoverSavedTurns(saved, now.Add(20*time.Second))
	if got := r.turns.State("agent"); got != turns.Working {
		t.Fatalf("record overwrote a hook: %v", got)
	}
}

func TestTurnHookMustBelongToTheCurrentLaunch(t *testing.T) {
	tracker := &turns.Tracker{}
	tracker.Prepared("agent", "new")
	tracker.Hook("agent", "Stop", map[string]any{"handline_launch": "old"}, 1)
	tracker.Hook("agent", "Stop", map[string]any{}, 1)
	if tracker.State("agent") != turns.Unknown {
		t.Fatal("an older hook changed the prepared launch")
	}
	tracker.Hook("agent", "UserPromptSubmit", map[string]any{"handline_launch": "new"}, 1)
	if tracker.State("agent") != turns.Working {
		t.Fatal("the current launch's hook was refused")
	}
	legacy := &turns.Tracker{}
	legacy.Hook("agent", "Stop", map[string]any{"handline_launch": "named"}, 1)
	if legacy.State("agent") != turns.Idle {
		t.Fatal("an old saved session refused its tagged hook")
	}
}

func TestAReplacedLaunchRejectsAnOldRecordRecovery(t *testing.T) {
	old := session{Handle: "pane", Folder: "folder", Launch: "old"}
	r := &Runner{sessions: map[string]session{"agent": old}, turns: &turns.Tracker{}}
	// A scan captured old before a launch replaced it.
	r.sessions["agent"] = session{Handle: "pane", Folder: "folder", Launch: "new"}
	r.recoverCurrent("agent", old, turns.Idle, liveProcess)
	if got := r.turns.State("agent"); got != turns.Unknown {
		t.Fatalf("old scan changed the new launch: %v", got)
	}
}
