package supervisor

import (
	"errors"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/delivery"
	"github.com/handline/handline/go/data/db"
)

// deafAgents have a live session that takes nothing typed at it.
type deafAgents struct{ *sessionAgents }

func (deafAgents) Send(_, _, _ string, _ delivery.Delivery) (delivery.Receipt, error) {
	return delivery.Receipt{}, errors.New("not taken")
}

func TestAReminderThatCannotBeTypedIsCountedAndEnds(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	head := r.task("bob", r.k("alice"), "the job")
	if _, err := r.DeliverQueued(r.DB, r.k("bob")); err != nil {
		t.Fatal(err)
	}
	r.Agents = deafAgents{r.Agents.(*sessionAgents)}
	row, _ := db.GetAgentState(r.DB, r.k("bob"))
	for range 8 {
		r.clock += 3 * 3600
		if sent, _ := r.NudgeForgottenResolve(r.DB, r.k("bob"), row, r.clock); sent {
			t.Fatal("a deaf session took it")
		}
	}
	if n := r.nudgeCount(r.DB, r.k("bob"), head); n != 3 || !r.nudgeExhausted(r.DB, r.k("bob"), head) {
		t.Fatalf("counted %d", n)
	}
}

func TestAChaseIsSaidToHaveStoppedOnceAndShownOnItsTask(t *testing.T) {
	r := newRig(t)
	r.agentUp("bob")
	r.agentUp("alice")
	r.task("bob", r.k("alice"), "the job")
	if _, err := r.DeliverQueued(r.DB, r.k("bob")); err != nil {
		t.Fatal(err)
	}
	told := func() (n int) {
		r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE target = ? AND body LIKE '%has stopped asking%'", r.k("alice")).Scan(&n))
		return n
	}
	chase := db.Chase{Task: 1, Agent: r.k("bob"), Cause: "held_ask"}
	for i := range 6 {
		permit, ok, err := r.Try(r.DB, chase, "its session closes and the task stays open", r.clock)
		r.must(err)
		if ok != (i < 3) || ok && permit.Cause() != "held_ask" {
			t.Fatalf("try %d: %v", i, ok)
		}
	}
	if told() != 1 {
		t.Fatalf("said %d times", told())
	}
	tk, err := db.GetTask(r.DB, 1)
	r.must(err)
	why, _, _, _, ok := r.taskReason(r.DB, tk, r.clock)
	if !ok || !strings.HasPrefix(why, "Handline stopped asking ") || !strings.HasSuffix(why, "its session closes and the task stays open") {
		t.Fatalf("%v %q", ok, why)
	}
	// news has no limit
	for range 5 {
		r.SayNow(r.DB, r.k("bob"), "the task moved", db.News("task moved"))
	}
	var news int
	r.must(r.DB.QueryRow("SELECT COUNT(*) FROM requests WHERE body = 'the task moved'").Scan(&news))
	if news != 5 {
		t.Fatalf("news %d", news)
	}
	// someone does something on the task: asking starts again
	_, err = db.AddComment(r.DB, 1, r.k("bob"), "on it")
	r.must(err)
	if _, ok, _ := r.Try(r.DB, chase, "again", r.clock); !ok {
		t.Fatal("a comment did not start the count again")
	}
}
