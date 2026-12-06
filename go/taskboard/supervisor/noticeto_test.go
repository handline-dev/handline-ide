package supervisor

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/actor"
)

func TestANoticeIsToldToTheOpenerAndTheFounderHearsOnceIfTheTaskDoesNotMoveInAnHour(t *testing.T) {
	r := newRig(t)
	tid := r.newTask(r.k("bob"), r.k("alice"), "the job")
	r.must(r.TellAbout(r.DB, r.k("alice"), r.k("bob"), tid, "bob looks stuck", "test", r.clock))
	var to string
	r.DB.QueryRow("SELECT target FROM requests WHERE body = 'bob looks stuck'").Scan(&to)
	if to != r.k("alice") {
		t.Fatalf("the opener is told: %q", to)
	}
	var linked int
	r.DB.QueryRow("SELECT COUNT(*) FROM task_requests l JOIN requests q ON q.id = l.request_id WHERE l.task_id = ? AND q.body = 'bob looks stuck'", tid).Scan(&linked)
	if linked != 1 {
		t.Fatalf("the notice is linked to its task: %d", linked)
	}
	founder := func() (string, bool) {
		raw, ok, err := db.Meta(r.DB, fmt.Sprintf("%sT%d", db.FounderNoticePrefix, tid))
		r.must(err)
		return raw, ok
	}
	r.must(r.SweepNoticeWatches(r.clock + db.NoticeWatchS - 1))
	if _, ok := founder(); ok {
		t.Fatal("told the founder before the hour")
	}
	r.must(r.SweepNotices(r.clock + db.NoticeWatchS)) // the tick's notice sweep runs it
	raw, ok := founder()
	var n db.FounderNotice
	if !ok || json.Unmarshal([]byte(raw), &n) != nil || n.Agent != r.k("alice") || n.Task != tid ||
		n.Text != fmt.Sprintf("T%d has not moved for 1h: the job", tid) {
		t.Fatalf("the founder hears once alice let it sit: %q", raw)
	}
	r.must(db.ClearMeta(r.DB, fmt.Sprintf("%sT%d", db.FounderNoticePrefix, tid)))
	r.must(r.SweepNoticeWatches(r.clock + 2*db.NoticeWatchS))
	if _, ok := founder(); ok {
		t.Fatal("the founder is told once")
	}
	// addressed to the founder or to an agent that is not registered, it goes to the workspace's contact; with none, an event keeps it
	teamtest.Seed(t, r.home, "bob/carol")
	carol := r.k("bob/carol")
	r.must(r.TellAbout(r.DB, actor.OwnerKey, carol, tid, "for the founder", "test", r.clock))
	r.must(r.TellAbout(r.DB, "nobody", carol, 0, "for nobody", "test", r.clock))
	var toBob int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND body IN ('for the founder', 'for nobody')", r.k("bob")).Scan(&toBob))
	if toBob != 2 {
		t.Fatalf("carol's contact bob is told both: %d", toBob)
	}
	r.must(r.TellAbout(r.DB, actor.OwnerKey, r.k("bob"), tid, "no one to tell", "test", r.clock))
	var sent, untold int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE body = 'no one to tell'").Scan(&sent))
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent = ? AND kind = ? AND json_extract(payload, '$.task_id') = ?", r.k("bob"), NoticeUntold, tid).Scan(&untold))
	if all, _ := db.FounderNotices(r.DB); sent != 0 || untold != 1 || len(all) != 0 {
		t.Fatalf("bob is his own contact: %d sent, %d events, founder %v", sent, untold, all)
	}
}
