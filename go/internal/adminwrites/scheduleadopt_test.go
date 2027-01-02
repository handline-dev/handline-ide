package adminwrites

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/scheduler/cronspec"
)

// The founder turns on the schedule a team template suggests for an agent's job, once; one the template does not suggest, and an agent
// hired from no template, are refused.
func TestScheduleAdoptWritesTheSuggestedScheduleOnce(t *testing.T) {
	r := newRig(t)
	if _, err := r.e.DB.Exec("UPDATE agents SET template = 'web-product', job = 'builder' WHERE id = (SELECT lead FROM workspaces WHERE name = 'alice')"); err != nil {
		t.Fatal(err)
	}
	key := teamtest.Key(t, r.home, "alice")
	suggested := cronspec.Schedule{Cron: "0 9 * * 1-5", Message: "Check last night's failed tests on main and fix the ones in your part, or tell the team's contact whose they are."}
	id := cronspec.SID(suggested)
	for i := 0; i < 2; i++ { // the second finds it already on
		m := r.one("schedule.adopt", `{"agent":"`+key+`","suggestion":"`+id+`","request_id":"`+strings.Repeat("a", 15)+string(rune('a'+i))+`"}`)
		r.result(m)
	}
	if got := cronspec.Of(r.home, key); len(got) != 1 || got[0] != suggested {
		t.Fatalf("one schedule, as written: %v", got)
	}
	if m := r.one("schedule.adopt", `{"agent":"`+key+`","suggestion":"nope","request_id":"bbbbbbbbbbbbbbbb"}`); r.code(m) != "not_found" {
		t.Errorf("a schedule its template does not suggest is not found: %v", m)
	}
	bob := teamtest.Key(t, r.home, "bob")
	if m := r.one("schedule.adopt", `{"agent":"`+bob+`","suggestion":"`+id+`","request_id":"cccccccccccccccc"}`); r.code(m) != "refused" {
		t.Errorf("an agent from no template is refused: %v", m)
	}
}
