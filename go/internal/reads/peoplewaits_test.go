package reads

import (
	"encoding/json"
	"testing"
	"time"
)

// Between two people, each reads the tasks the other asked for that wait on them and the tasks they asked for that wait on the other,
// the same two lists from either side; an ask put off waits on no one, and one's own row carries none.
func TestPeopleReadTheWaitsBetweenThemBothWays(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 0), (3, 'Lee', 'member', 0)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, reporter, created_at, queued_by, sent_at) VALUES"+
		"(1, 'mia asks', 'bob', 'p2', '', 1, 'bob', 1), (2, 'mia asks, put off', 'bob', 'p2', '', 1, 'bob', 1), "+
		"(3, 'the owner asks', 'bob', 'p1', '', 1, 'bob', 1), (4, 'answers to mia', 'bob', 'bob', 'p2', 1, 'bob', 1)")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES"+
		"(1, 1, 'p1', 'look', 'bob', 1), (2, 1, 'p1', 'look', 'bob', 1), (3, 1, 'p2', 'look', 'bob', 1), (4, 1, 'p1', 'look', 'bob', 1)")
	deferNav(t, e, `{"task:2": {"until": "`+stamp(time.Now().Add(time.Hour).Unix())+`"}}`)
	waits := func(viewer string) map[string]string {
		t.Helper()
		out, err := e.asCaller((*Env).peopleList)(asPerson(viewer, "member"), nil)
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(out)
		var got struct{ People []map[string]any }
		if err := json.Unmarshal(b, &got); err != nil {
			t.Fatal(err)
		}
		by := map[string]string{}
		for _, p := range got.People {
			if w, ok := p["waits"]; ok {
				wb, _ := json.Marshal(w)
				by[p["key"].(string)] = string(wb)
			}
		}
		return by
	}
	owner := waits("p1")
	if owner["p1"] != "" || !sameJSON(owner["p2"], `{"on_you":[1,4],"on_them":[3]}`) {
		t.Errorf("the owner reads %v", owner)
	}
	if !sameJSON(owner["p3"], `{"on_you":[],"on_them":[]}`) {
		t.Errorf("the owner reads Lee's waits as %s", owner["p3"])
	}
	mia := waits("p2")
	if mia["p2"] != "" || !sameJSON(mia["p1"], `{"on_you":[3],"on_them":[1,4]}`) {
		t.Errorf("mia reads %v", mia)
	}
}
