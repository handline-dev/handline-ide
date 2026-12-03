package usage

import (
	"strconv"
	"testing"
	"time"
)

func TestTheWeekStartsMondayAtMidnightInItsZone(t *testing.T) {
	loc := time.FixedZone("x", 9*3600)
	for _, at := range []time.Time{time.Date(2026, 12, 3, 16, 0, 0, 0, loc), time.Date(2026, 11, 30, 0, 0, 0, 0, loc), time.Date(2026, 12, 6, 23, 59, 0, 0, loc)} {
		if got := WeekStart(at); !got.Equal(time.Date(2026, 11, 30, 0, 0, 0, 0, loc)) {
			t.Errorf("%v: %v", at, got)
		}
	}
	if Family("claude-opus-5-5") != "opus" || Family("claude-fable-5-2") != "fable" || Family("gpt-5") != "gpt" || Family("odd") != "odd" {
		t.Fatal("family")
	}
}

func TestTheWeeksSpendIsByModelAndByAgentWithTheMedianOfItsFinishedTasks(t *testing.T) {
	e, q, now := ownerEnv(t)
	// One input token of haiku costs a millionth of a dollar.
	put := func(req string, ts int64, model, agent string, task int64, millionths int64) {
		t.Helper()
		c := Call{Session: "s-" + agent, Req: req, TS: ts, Model: model, Tokens: Tokens{Inp: millionths}}
		if err := saveCalls(q, "gamma", "", []Call{c}, fixed(map[string]Charge{"s-" + agent: {Agent: agent, Task: task}})); err != nil {
			t.Fatal(err)
		}
	}
	since := *now - 1000
	put("old", since-10, "claude-haiku-5-5", "a1", 1, 5_000_000) // before the week
	put("1", since+10, "claude-haiku-5-5", "a1", 1, 1_000_000)
	put("2", since+20, "claude-haiku-5-5", "a1", 2, 3_000_000)
	put("3", since+30, "claude-haiku-5-5", "a2", 3, 2_000_000)
	put("4", since+40, "claude-haiku-4-5", "a2", 3, 2_000_000)
	if _, err := q.Exec("UPDATE tasks SET done_at = ? WHERE id IN (1, 2)", since+50); err != nil {
		t.Fatal(err)
	}
	w, err := e.Week(q, since)
	if err != nil {
		t.Fatal(err)
	}
	if w.ByModel["haiku"] < 7.9 || w.ByModel["haiku"] > 8.1 || w.USD != w.ByModel["haiku"] {
		t.Fatalf("by model: %v %v", w.USD, w.ByModel)
	}
	if len(w.Agents) != 2 || w.Agents[0].Agent != "a1" || w.Agents[0].Tasks != 2 || w.Agents[1].Tasks != 0 || w.Agents[1].Median != 0 {
		t.Fatalf("agents: %+v", w.Agents)
	}
	// a1's T1 cost 5+1 (its call before the week is still the task's), T2 3: the median of 6 and 3.
	if m := w.Agents[0].Median; m < 4.49 || m > 4.51 {
		t.Fatalf("median: %v", m)
	}
}

// An agent's usual is the median cost of its tasks finished in the last week, one no call was charged to left out; a day's spend is every call in it, and each task's own.
func TestUsualIsTheWeeksMedianAndADayIsItsCalls(t *testing.T) {
	e, q, now := ownerEnv(t)
	put := func(req string, ts int64, agent string, task int64, millionths int64) {
		t.Helper()
		c := Call{Session: "s-" + agent, Req: req, TS: ts, Model: "claude-haiku-5-5", Tokens: Tokens{Inp: millionths}}
		if err := saveCalls(q, "gamma", "", []Call{c}, fixed(map[string]Charge{"s-" + agent: {Agent: agent, Task: task}})); err != nil {
			t.Fatal(err)
		}
	}
	put("1", *now-100, "a1", 1, 1_000_000)
	put("2", *now-90, "a1", 2, 3_000_000)
	put("3", *now-80, "a2", 3, 9_000_000)
	for _, s := range []string{
		"UPDATE tasks SET owner = 'a1', done_at = " + strconv.FormatInt(*now-50, 10) + " WHERE id IN (1, 2)",
		"UPDATE tasks SET owner = 'a2', done_at = " + strconv.FormatInt(*now-UsualWindowS-1, 10) + " WHERE id = 3", // out of the week
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, done_at) VALUES(4, 'no work', 'a1', 'lead', 1, " + strconv.FormatInt(*now-40, 10) + ")",
	} {
		if _, err := q.Exec(s); err != nil {
			t.Fatal(err)
		}
	}
	u, err := e.Usual(q, *now)
	if err != nil {
		t.Fatal(err)
	}
	if len(u) != 1 || u["a1"] < 1.99 || u["a1"] > 2.01 {
		t.Fatalf("usual: %v", u)
	}
	d, err := e.Between(q, *now-95, *now)
	if err != nil {
		t.Fatal(err)
	}
	if d.USD < 11.9 || d.USD > 12.1 || len(d.ByTask) != 2 || d.ByTask[3] < 8.9 {
		t.Fatalf("day: %+v", d)
	}
}
