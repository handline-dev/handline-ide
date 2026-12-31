package taskwrites

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
)

func TestFinishWaitsForTheCopyAndRechecksTheCurrentTask(t *testing.T) {
	for _, changeTask := range []bool{false, true} {
		name := "copy arrives"
		if changeTask {
			name = "current task changes"
		}
		t.Run(name, func(t *testing.T) {
			e := newScreenEnv(t)
			e.task(1)
			sha := e.git("rev-parse", "HEAD")
			execArgs(t, e.d, "UPDATE tasks SET device = 'runner' WHERE id = 1")
			execArgs(t, e.d, "INSERT INTO agent_state(agent, state, updated, current_task) VALUES(?, 'RUNNING', 1, 1) ON CONFLICT(agent) DO UPDATE SET current_task = 1", e.worker)
			claim, ref, _, _, err := workrefs.Current(e.d, 1)
			if err != nil {
				t.Fatal(err)
			}
			e.git("update-ref", ref, sha)
			updated := make(chan error, 1)
			go func() {
				time.Sleep(300 * time.Millisecond)
				if changeTask {
					_, err := e.d.Exec("UPDATE agent_state SET current_task = NULL WHERE agent = ?", e.worker)
					updated <- err
					return
				}
				updated <- workrefs.NoteCopied(e.d, 1, claim, sha, e.repo, 1)
			}()
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_, work, err := waitFinishCopy(ctx, e.d, e.worker, 1, "runner", sha)
			if updateErr := <-updated; updateErr != nil {
				t.Fatal(updateErr)
			}
			if changeTask {
				if err == nil || !strings.Contains(err.Error(), "hl task start T1") {
					t.Fatalf("current task changed: %v", err)
				}
			} else if err != nil || work.SHA != sha {
				t.Fatalf("copy = %q, err = %v", work.SHA, err)
			}
		})
	}
}
