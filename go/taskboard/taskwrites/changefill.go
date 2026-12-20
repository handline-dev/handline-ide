package taskwrites

import (
	"context"
	"database/sql"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/paths"
)

// filledMeta marks a folder whose tasks' changes were filled from their commit subjects: task_changes_filled:<folder>.
const filledMeta = "task_changes_filled:"

// FillRecordedChanges records, once per folder of every workspace, the change of each task the daemon recorded none for, from the
// commits whose subject names it (the "(T<n>)" suffix agents wrote before the daemon recorded a finish's change): those landed on the
// default branch and on local branches. A folder that cannot be read is tried again at the next start.
func FillRecordedChanges(d *sql.DB, home string, log func(string, ...any)) {
	seen := map[string]bool{}
	r := team.NewRoster(home)
	for _, agent := range paths.ListAgents(home) {
		for _, repo := range r.Repos(agent) {
			if seen[repo] {
				continue
			}
			seen[repo] = true
			if n, err := fillRepo(d, repo); err != nil {
				log("task changes: %s not filled from commit subjects: %v", repo, err)
			} else if n > 0 {
				log("task changes: %d tasks' changes in %s filled from commit subjects", n, repo)
			}
		}
	}
}

// fillRepo fills repo's tasks' changes (FillRecordedChanges) unless it was filled before: how many tasks it recorded.
func fillRepo(d *sql.DB, repo string) (int, error) {
	if _, done, err := db.Meta(d, filledMeta+repo); err != nil || done {
		return 0, err
	}
	commits, err := gitrun.NamedCommits(repo)
	if err != nil {
		return 0, err
	}
	byTask := map[int64]*db.RecordedChange{}
	var order []int64
	for i := len(commits) - 1; i >= 0; i-- { // oldest first; the newest names the tip
		c := commits[i]
		for _, tid := range gitrun.NamedTasks(c.Subject) {
			ch := byTask[tid]
			if ch == nil {
				ch = &db.RecordedChange{Task: tid, Repo: repo}
				byTask[tid] = ch
				order = append(order, tid)
			}
			ch.Tip = c.SHA
			ch.Commits = append(ch.Commits, c)
		}
	}
	tx, err := d.BeginTx(context.Background(), nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()
	n := 0
	at := time.Now().Unix()
	for _, tid := range order {
		if fill, err := db.TaskUnrecorded(tx, tid); err != nil {
			return 0, err
		} else if !fill {
			continue
		}
		if err := db.RecordTaskChange(tx, *byTask[tid], at); err != nil {
			return 0, err
		}
		n++
	}
	if err := db.SetMeta(tx, filledMeta+repo, "1"); err != nil {
		return 0, err
	}
	return n, tx.Commit()
}
