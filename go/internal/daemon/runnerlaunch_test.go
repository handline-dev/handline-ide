package daemon

import (
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
)

// slowSend is a runner's terminals on a busy machine: the command it types has run, and its launch been answered, before Send returns.
type slowSend struct{ runner.Terminals }

func (s slowSend) Send(handle, text string, enter bool) (bool, string) {
	ok, why := s.Terminals.Send(handle, text, enter)
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		screen := s.ReadScreen(handle, 40)
		if screen == nil {
			break
		}
		if shown := strings.Join(screen.Tail, "\n"); strings.Contains(shown, "launched-5") || strings.Contains(shown, "hl launch: ") {
			break
		}
	}
	return ok, why
}

// hl launch asks for its launch as soon as its command is typed, which may be before the typing returns: the runner holds the session
// by then.
func TestALaunchAskedBeforeItsCommandFinishedTypingFindsItsSession(t *testing.T) {
	t.Parallel()
	master, node, rhome, hl, _ := masterWithRunnerAs(t, nil, func(c *runner.Config) { c.Term = slowSend{c.Term} })
	mem := t.TempDir()
	writeMemory(t, mem, "remember-42")
	if screen := launchWritingMemory(t, master, node, rhome, hl, "bob", mem); !strings.Contains(screen, "launched-5") {
		t.Fatalf("the launch did not start: %q", screen)
	}
}
