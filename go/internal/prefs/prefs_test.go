package prefs

import (
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

func set(t *testing.T, d *sql.DB, person string, changes map[string]any, agents []string, waits ...string) error {
	t.Helper()
	tx, err := d.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	n, err := navOf(tx, person)
	if err != nil {
		t.Fatal(err)
	}
	waiting := map[string]bool{}
	for _, key := range waits {
		waiting[key] = true
	}
	if err := apply(&n, changes, agents, waiting); err != nil {
		return err
	}
	if err := save(tx, person, n); err != nil {
		t.Fatal(err)
	}
	return tx.Commit()
}

func TestAPersonsPrefsStartAsTheDefaultsAndEachKeyGivenReplacesItsOwn(t *testing.T) {
	d := storetest.Open(t)
	if n, _ := navOf(d, "human"); n.Layout != "tree" || len(n.Pins) != 0 || n.UnreadOnly || n.Order == nil || len(n.Order) != 0 || n.Folded == nil || len(n.Folded) != 0 ||
		n.WorkspaceOrder == nil || len(n.WorkspaceOrder) != 0 {
		t.Fatalf("defaults: %+v", n)
	}
	agents := []string{"a", "b"}
	if err := set(t, d, "human", map[string]any{"pins": []any{"b", "a"}, "layout": "flat"}, agents); err != nil {
		t.Fatal(err)
	}
	if err := set(t, d, "human", map[string]any{"unread_only": true, "hidden": []any{"idle"}, "order": []any{"b", "a"}, "folded": []any{"w2"}, "workspace_order": []any{"w2", "w1"}}, agents); err != nil {
		t.Fatal(err)
	}
	n, _ := navOf(d, "human")
	if !slices.Equal(n.Pins, []string{"b", "a"}) || n.Layout != "flat" || !n.UnreadOnly || !slices.Equal(n.Hidden, []string{"idle"}) ||
		!slices.Equal(n.Order, []string{"b", "a"}) || !slices.Equal(n.Folded, []string{"w2"}) || !slices.Equal(n.WorkspaceOrder, []string{"w2", "w1"}) {
		t.Fatalf("%+v", n)
	}
}

func TestABadChangeIsRefusedNamingItsFieldAndKeepsNothing(t *testing.T) {
	d := storetest.Open(t)
	for _, c := range []struct {
		changes map[string]any
		field   string
	}{
		{map[string]any{"pins": []any{"ghost"}}, "changes.nav.pins"},
		{map[string]any{"pins": []any{"a", "a"}}, "changes.nav.pins"},
		{map[string]any{"collapsed": []any{"a"}}, "changes.nav.collapsed"}, // a key NavPrefs no longer has
		{map[string]any{"order": []any{"ghost"}}, "changes.nav.order"},
		{map[string]any{"order": []any{"a", "a"}}, "changes.nav.order"},
		{map[string]any{"order": "a"}, "changes.nav.order"},
		{map[string]any{"folded": []any{"w1", "w1"}}, "changes.nav.folded"},
		{map[string]any{"folded": "w1"}, "changes.nav.folded"},
		{map[string]any{"workspace_order": []any{"w1", "w1"}}, "changes.nav.workspace_order"},
		{map[string]any{"workspace_order": "w1"}, "changes.nav.workspace_order"},
		{map[string]any{"hidden": []any{"asleep"}}, "changes.nav.hidden"},
		{map[string]any{"layout": "grid"}, "changes.nav.layout"},
		{map[string]any{"unread_only": "yes"}, "changes.nav.unread_only"},
		{map[string]any{"layout": "flat", "colour": "red"}, "changes.nav.colour"},
	} {
		err := set(t, d, "human", c.changes, []string{"a"})
		if err == nil || !strings.Contains(err.Error(), strings.TrimPrefix(c.field, "changes.nav.")) {
			t.Fatalf("%v: %v", c.changes, err)
		}
	}
	if n, _ := navOf(d, "human"); n.Layout != "tree" {
		t.Fatalf("a refused change was kept: %+v", n)
	}
}

func TestARetiredAgentLeavesPinsAndOrder(t *testing.T) {
	d := storetest.Open(t)
	agents := []string{"a", "b", "c"}
	if err := set(t, d, "human", map[string]any{"pins": []any{"a", "b", "c"}, "order": []any{"c", "b", "a"}}, agents); err != nil {
		t.Fatal(err)
	}
	if err := set(t, d, "other", map[string]any{"order": []any{"b", "a", "c"}}, agents); err != nil { // the order alone names them
		t.Fatal(err)
	}
	tx, _ := d.Begin()
	if err := Forget(tx, "b"); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	n, _ := navOf(d, "human")
	if !slices.Equal(n.Pins, []string{"a", "c"}) || !slices.Equal(n.Order, []string{"c", "a"}) {
		t.Fatalf("%+v", n)
	}
	if n, _ := navOf(d, "other"); !slices.Equal(n.Order, []string{"a", "c"}) {
		t.Fatalf("an order-only change was not stored: %+v", n)
	}
}

func TestLaterMergesByItemAndNullClearsOne(t *testing.T) {
	d := storetest.Open(t)
	must := func(later map[string]any) {
		t.Helper()
		if err := set(t, d, "human", map[string]any{"later": later}, nil, "task:1", "comment:7", "machine:disk"); err != nil {
			t.Fatal(err)
		}
	}
	must(map[string]any{"task:1": map[string]any{"until": "2099-11-01T09:00:00+09:00"}, "comment:7": map[string]any{"after_task": json.Number("4")}})
	must(map[string]any{"machine:disk": map[string]any{"until": "2099-11-02T00:00:00Z"}, "comment:7": nil})
	got, _ := LaterOf(d, "human")
	if len(got) != 2 || got["task:1"].Until != "2099-11-01T00:00:00Z" || got["machine:disk"].Until != "2099-11-02T00:00:00Z" {
		t.Fatalf("%+v", got)
	}
	must(map[string]any{"task:1": nil, "machine:disk": nil})
	if n, _ := navOf(d, "human"); n.Later != nil {
		t.Errorf("later kept after the last was cleared: %+v", n.Later)
	}
}

func TestLaterRefusesWhatIsNotADeferral(t *testing.T) {
	d := storetest.Open(t)
	for name, later := range map[string]any{
		"not an object":       []any{},
		"a prompt":            map[string]any{"prompt:fp1": map[string]any{"until": "2099-11-01T00:00:00Z"}},
		"a proposal":          map[string]any{"proposal:11": map[string]any{"until": "2099-11-01T00:00:00Z"}},
		"a key with no id":    map[string]any{"task:": map[string]any{"after_task": json.Number("1")}},
		"both until and task": map[string]any{"task:1": map[string]any{"until": "2099-11-01T00:00:00Z", "after_task": float64(2)}},
		"neither":             map[string]any{"task:1": map[string]any{}},
		"a time that is not":  map[string]any{"task:1": map[string]any{"until": "tomorrow"}},
		"a task that is not":  map[string]any{"task:1": map[string]any{"after_task": json.Number("1.5")}},
		"a task of zero":      map[string]any{"task:1": map[string]any{"after_task": json.Number("0")}},
	} {
		if err := set(t, d, "human", map[string]any{"later": later}, nil); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	if n, _ := navOf(d, "human"); n.Later != nil {
		t.Errorf("a refusal left %+v", n.Later)
	}
}

// An entry stays while its item waits, over or not, and goes once it is over and the item waits no more. Each says when it was given, which only the
// daemon reads; a time that has passed is kept as now, whatever clock sent it.
func TestASetKeepsTheDeferralsOfWhatStillWaits(t *testing.T) {
	d := storetest.Open(t)
	before := time.Now().UTC().Format(time.RFC3339)
	put := func(later map[string]any, waits ...string) map[string]Later {
		t.Helper()
		if err := set(t, d, "human", map[string]any{"later": later}, nil, waits...); err != nil {
			t.Fatal(err)
		}
		got, _ := LaterOf(d, "human")
		return got
	}
	got := put(map[string]any{"task:1": map[string]any{"until": "2020-01-01T00:00:00Z"}, "comment:2": map[string]any{"after_task": json.Number("4")}}, "task:1", "comment:2")
	if l := got["task:1"]; len(got) != 2 || l.At < before || l.Until != l.At || got["comment:2"].At < before {
		t.Fatalf("%+v", got)
	}
	if got = put(map[string]any{"task:3": map[string]any{"until": "2099-01-01T00:00:00Z"}}, "task:1"); len(got) != 2 || got["task:1"].Until == "" || got["task:3"].Until == "" {
		t.Fatalf("what waits stays, and a time to come: %+v", got)
	}
	if got = put(map[string]any{}); len(got) != 1 || got["task:3"].Until == "" {
		t.Fatalf("an ended one outlived its item: %+v", got)
	}
	nav, err := Of(d, "human")
	if err != nil {
		t.Fatal(err)
	}
	if l := nav["nav"].(Nav).Later["task:3"]; l.At != "" || l.Until == "" {
		t.Fatalf("the reply has %+v", l)
	}
}

func TestAStoredFoldListFromBeforeItWasDroppedLoadsAndGoesAtTheNextSave(t *testing.T) {
	d := storetest.Open(t)
	if _, err := d.Exec(`INSERT INTO prefs(person, nav, updated_at) VALUES('human', '{"pins":["a"],"layout":"flat","collapsed":["a"],"order":[]}', 1)`); err != nil {
		t.Fatal(err)
	}
	if n, err := navOf(d, "human"); err != nil || !slices.Equal(n.Pins, []string{"a"}) || n.Layout != "flat" {
		t.Fatalf("%+v %v", n, err)
	}
	if err := set(t, d, "human", map[string]any{"unread_only": true}, []string{"a"}); err != nil {
		t.Fatal(err)
	}
	var raw string
	if err := d.QueryRow("SELECT nav FROM prefs WHERE person = 'human'").Scan(&raw); err != nil || strings.Contains(raw, "collapsed") {
		t.Fatalf("%s %v", raw, err)
	}
}
