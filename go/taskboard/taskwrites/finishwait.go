package taskwrites

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrefs"
)

// waitFinishCopy gives the runner's just-requested report and copy time to arrive without another finish attempt.
func waitFinishCopy(ctx context.Context, database *sql.DB, agent string, task int64, device, sha string) (string, workrefs.Row, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, 35*time.Second)
	defer cancel()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		current, held, err := db.CurrentTask(database, agent)
		if err != nil {
			return "", workrefs.Row{}, err
		}
		if !held || current != task {
			return "", workrefs.Row{}, refusal(fmt.Sprintf("T%d is not your current task: run `hl task start T%d`, then finish again", task, task))
		}
		node, work, err := workrefs.ForFinish(database, task)
		if err != nil {
			return node, work, err
		}
		needsStart, err := workrefs.NeedsStart(database, task)
		if err != nil {
			return node, work, err
		}
		if node != device || needsStart || sha == "" || work.SHA == sha && work.Folder != "" {
			return node, work, nil
		}
		select {
		case <-ctx.Done():
			if err := caller.Err(); err != nil {
				return node, work, err
			}
			return node, work, nil
		case <-ticker.C:
		}
	}
}
