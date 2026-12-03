package costask

import (
	"strings"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

// The holder of a doing task past its assignee's times-usual is asked once; a task below it, one not doing, an agent with the setting at
// 0 and an agent with no usual are asked nothing.
func TestAHolderIsAskedOnceWhenItsTaskRunsPastTimesUsual(t *testing.T) {
	d := storetest.Open(t)
	for _, s := range []string{
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, sent_at) VALUES" +
			"(1, 'costly', 'a1', 'lead', 1, 1), (2, 'cheap', 'a2', 'lead', 1, 1), (3, 'queued', 'a3', 'lead', 1, NULL), " +
			"(4, 'off', 'a4', 'lead', 1, 1), (5, 'new hand', 'a5', 'lead', 1, 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a1', 'busy', 1, 1), ('a2', 'busy', 1, 2), ('a3', 'busy', 1, NULL), " +
			"('a4', 'busy', 1, 4), ('a5', 'busy', 1, 5)",
	} {
		if _, err := d.Exec(s); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	asked, priced := map[string][]string{}, 0
	a := &Asker{Ports: Ports{
		Times: func(agent string) int64 {
			if agent == "a4" {
				return 0
			}
			return 3
		},
		Usual: func(db.Q, int64) (map[string]float64, error) {
			return map[string]float64{"a1": 2, "a2": 2, "a3": 2, "a4": 2}, nil
		},
		Spend: func(_ db.Q, ids []int64) (map[int64]*usage.Spend, error) {
			priced += len(ids)
			out := map[int64]*usage.Spend{}
			for _, id := range ids {
				out[id] = &usage.Spend{USD: map[int64]float64{1: 6.5, 2: 5, 3: 50, 4: 50, 5: 50}[id]}
			}
			return out, nil
		},
		Ask: func(_ db.Q, agent, text string) error { asked[agent] = append(asked[agent], text); return nil },
	}}
	for range 2 {
		if err := a.Sweep(d, 100); err != nil {
			t.Fatal(err)
		}
	}
	if priced != 2 { // T1 and T2 once each: T5's owner has no usual, and within CheckEveryS nothing is priced again
		t.Fatalf("priced %d", priced)
	}
	if err := a.Sweep(d, 100+CheckEveryS); err != nil {
		t.Fatal(err)
	}
	if priced != 3 { // T2 again, T1 asked already
		t.Fatalf("priced %d after a minute", priced)
	}
	if len(asked) != 1 || len(asked["a1"]) != 1 || !strings.Contains(asked["a1"][0], "hl task reason T1") || !strings.Contains(asked["a1"][0], "$6.50") {
		t.Fatalf("asked %v", asked)
	}
}
