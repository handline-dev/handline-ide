package reads

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
)

// A story's sub-task (one opened as a draft) is committed on <assignee>-<the first words of its title>, the branch its delivery names,
// with no task number in it; a plain task has none.
func TestAStorysSubTaskBranchIsNamedForItsAssignee(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "shop", "")
	addAgent(t, e, "shop/wb", "")
	key := teamtest.Key(t, e.Home, "shop/wb")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(7, 'Draw the badge on the card''s corner', '"+key+"', 'p1', 1), (8, 'plain', '"+key+"', 'p1', 1)")
	run(t, e, `INSERT INTO events(ts, agent, kind, payload) VALUES(1, 'p1', 'task_new', '{"task_id": 7, "draft": true}'), (1, 'p1', 'task_new', '{"task_id": 8}')`)
	for tid, want := range map[int64]string{7: "wb-draw-the-badge-on", 8: ""} {
		if got, err := db.StoryBranch(e.DB, tid, nil); err != nil || got != want {
			t.Errorf("T%d: %q %v", tid, got, err)
		}
	}
}
