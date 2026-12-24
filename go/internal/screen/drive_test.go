package screen

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

func driving(t *testing.T) (*Env, *[]map[string]any, *fakeHelper) {
	e, _ := env(t, granted)
	var acted []map[string]any
	h := e.Helper.(*fakeHelper)
	h.acted, h.tree, h.treeAfter = &acted, "1 window Downloads\n2 button Save\n3 text field", "1 window Downloads\n2 button Save\n3 text field hello\n4 button Done"
	return e, &acted, h
}

var asked int

// control is one act with a new ask, unless p names one.
func control(e *Env, p map[string]any) (map[string]any, error) {
	asked++
	q := map[string]any{"agent": "a1", "app": "Finder", "why": "try", "ask": fmt.Sprint("k", asked)}
	for k, v := range p {
		q[k] = v
	}
	got, err := e.control(&rpc.Conn{}, q)
	m, _ := got.(map[string]any)
	return m, err
}

// A click names an element, or a point in picture pixels that is mapped back by the picture's scale; the result says the window, the
// tree lines that changed and the fresh picture.
func TestAClickByElementAndByPoint(t *testing.T) {
	e, acted, _ := driving(t)
	if _, err := e.see(&rpc.Conn{}, map[string]any{"agent": "a1", "app": "Finder", "why": "look", "ask": "k"}); err != nil {
		t.Fatal(err)
	}
	got, err := control(e, map[string]any{"action": "click", "element": json.Number("2")})
	if err != nil {
		t.Fatal(err)
	}
	diff := got["diff"].(map[string]any)
	if diff["added_count"] != 2 || diff["removed_count"] != 1 || got["suspected_noop"] != false || got["path"] == "" || got["element"] != int64(2) {
		t.Fatalf("result %+v", got)
	}
	if _, err := control(e, map[string]any{"action": "click", "x": json.Number("100"), "y": json.Number("60")}); err != nil {
		t.Fatal(err)
	}
	pt := (*acted)[1]["params"].(map[string]any)
	if (*acted)[1]["method"] != "click" || pt["x"] != 50.0 || pt["y"] != 30.0 || pt["elementIndex"] != nil {
		t.Fatalf("point %+v", (*acted)[1])
	}
	if _, err := control(e, map[string]any{"action": "click"}); err == nil {
		t.Fatal("a click with no target")
	}
}

func TestTypeKeyAndScrollGoToTheHelperAndANoopIsFlagged(t *testing.T) {
	e, acted, h := driving(t)
	h.noop = true
	for _, p := range []map[string]any{{"action": "type", "text": "hi"}, {"action": "key", "key": "return"}, {"action": "key", "key": "cmd+a"},
		{"action": "scroll", "direction": "down", "element": json.Number("1")}} {
		got, err := control(e, p)
		if err != nil || got["suspected_noop"] != true {
			t.Fatalf("%v: %v %v", p, got, err)
		}
	}
	var methods []string
	for _, a := range *acted {
		methods = append(methods, a["method"].(string))
	}
	if strings.Join(methods, " ") != "typeText pressKey hotkey scroll" {
		t.Fatalf("methods %v", methods)
	}
	if _, err := control(e, map[string]any{"action": "scroll", "direction": "sideways", "element": json.Number("1")}); err == nil {
		t.Fatal("bad direction")
	}
}

// A refused key or app reaches the helper never, typed text is never kept in the event, and an act is refused when a person says no.
func TestRefusedActsDoNotReachTheHelperAndTextIsNotKept(t *testing.T) {
	e, acted, _ := driving(t)
	if _, err := control(e, map[string]any{"action": "key", "key": "cmd+q"}); err == nil || !strings.Contains(err.Error(), "never pressed") {
		t.Fatalf("quit: %v", err)
	}
	if _, err := control(e, map[string]any{"action": "type", "text": "hunter2-secret"}); err != nil {
		t.Fatal(err)
	}
	allowing(e, Answer{Note: "no"})
	e.EndControl("a1")
	if _, err := control(e, map[string]any{"action": "click", "element": json.Number("1")}); err == nil {
		t.Fatal("denied click ran")
	}
	if len(*acted) != 1 {
		t.Fatalf("acted %v", *acted)
	}
	var all string
	if err := e.DB.QueryRow(`SELECT group_concat(payload) FROM events WHERE kind = ?`, ControlEvent).Scan(&all); err != nil || strings.Contains(all, "hunter2") || !strings.Contains(all, "text_length") {
		t.Fatalf("events %v %v", all, err)
	}
}

// A point outside the window is refused, as is one in a window not read yet, and a call sent again with the same ask is answered
// from the first run, not run twice.
func TestAPointStaysInTheWindowAndAnActRunsOncePerAsk(t *testing.T) {
	e, acted, _ := driving(t)
	if _, err := control(e, map[string]any{"action": "click", "x": json.Number("10"), "y": json.Number("10")}); err == nil {
		t.Fatal("a point before any read")
	}
	if _, err := e.see(&rpc.Conn{}, map[string]any{"agent": "a1", "app": "Finder", "why": "look", "ask": "s"}); err != nil {
		t.Fatal(err)
	}
	for _, pt := range [][2]string{{"-1", "10"}, {"10", "601"}, {"801", "10"}} {
		if _, err := control(e, map[string]any{"action": "click", "x": json.Number(pt[0]), "y": json.Number(pt[1])}); err == nil {
			t.Fatalf("point %v outside the window ran", pt)
		}
	}
	for range 2 {
		if _, err := control(e, map[string]any{"action": "type", "text": "x", "ask": "same"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*acted) != 1 {
		t.Fatalf("acted %d times", len(*acted))
	}
}
