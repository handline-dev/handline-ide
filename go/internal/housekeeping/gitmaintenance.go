package housekeeping

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
)

const gitMaintenanceEvery = int64(24 * time.Hour / time.Second)

// GitMaintenance lets the tick schedule one batch at a time. The worker uses the
// repository list from the tick and holds no database connection while Git runs.
type GitMaintenance struct {
	Log  func(string)
	Stop <-chan struct{}

	started int64
	done    <-chan struct{}
	git     func(string, time.Duration, ...string) gitrun.Result
}

// Check starts a batch at startup and then at most once a day, off the tick.
func (m *GitMaintenance) Check(q db.Q, now int64) error {
	if m.done != nil {
		select {
		case <-m.done:
		default:
			return nil
		}
		if now-m.started < gitMaintenanceEvery {
			return nil
		}
	}
	repos, err := team.DeskRepositories(q)
	if err != nil {
		return err
	}
	done := make(chan struct{})
	m.started, m.done = now, done
	go func() {
		defer close(done)
		m.maintain(repos)
	}()
	return nil
}

func (m *GitMaintenance) maintain(repos []string) {
	run := m.git
	if run == nil {
		run = gitrun.RunTimeout
	}
	for _, repo := range repos {
		select {
		case <-m.Stop:
			return
		default:
		}
		// Foreground Git holds the object store's maintenance lock until it finishes.
		result := run(repo, 10*time.Minute, "-c", "maintenance.auto=true", "-c", "gc.auto=6700", "maintenance", "run", "--auto", "--no-detach")
		if result.RC == 129 && strings.Contains(result.Stderr, "no-detach") {
			// Older Git keeps maintenance itself in the foreground but may detach its GC child.
			result = run(repo, 10*time.Minute, "-c", "maintenance.auto=true", "-c", "gc.auto=6700", "-c", "gc.autoDetach=false", "maintenance", "run", "--auto")
		}
		if result.RC != 0 {
			m.Log(fmt.Sprintf("git maintenance in %s: %s", repo, strings.TrimSpace(result.Stderr)))
		} else {
			m.Log(fmt.Sprintf("git maintenance in %s finished", repo))
		}
	}
}
