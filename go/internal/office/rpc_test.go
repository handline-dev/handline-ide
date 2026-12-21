package office

import (
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/rpctest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }
func (a auth) SessionsReadable() error    { return nil }

// caller calls one method on a server of its own as as (an agent key, "" for the founder); a write gets a request id of its own.
func caller(t *testing.T, d *sql.DB, home string) func(as, method, params string) map[string]any {
	return callerAsking(t, d, home, nil)
}

// callerAsking is caller on servers whose agents' hangs go to ask.
func callerAsking(t *testing.T, d *sql.DB, home string, ask Asker) func(as, method, params string) map[string]any {
	n := 0
	return func(as, method, params string) map[string]any {
		n++
		params += fmt.Sprintf(`,"request_id":"r%d"`, n)
		s := rpc.NewServer(auth{as}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		Register(s, home, ask)
		return rpctest.Call(t, s, "founder", `{"jsonrpc":"2.0","id":2,"method":"`+method+`","params":{`+params+`}}`)[0]
	}
}

func result(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	r, ok := m["result"].(map[string]any)
	if !ok {
		t.Fatalf("want a result: %v", m)
	}
	return r
}

func refusedRPC(t *testing.T, m map[string]any, words string) {
	t.Helper()
	e, _ := m["error"].(map[string]any)
	if e == nil || !strings.Contains(fmt.Sprint(e), words) {
		t.Fatalf("want refused %q: %v", words, m)
	}
}

func TestAnOfficeIsChangedOnlyByWhomItsRulesLetAndOnlyFromWhatTheyRead(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/two", "gp/three", "other/x")
	worker, stranger := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "other/x")
	var ws int64
	d.QueryRow("SELECT id FROM workspaces WHERE name = 'gp'").Scan(&ws)
	w := fmt.Sprintf(`"workspace":"w%d"`, ws)
	call := caller(t, d, home)
	layout, err := os.ReadFile("testdata/roomy4.json")
	if err != nil {
		t.Fatal(err)
	}
	sofa := first(office(t, "roomy4"), "sofa").ID
	moveSofa := func(as string, base int, by string, extra string) map[string]any {
		return call(as, "office.change", fmt.Sprintf(`%s,"base":%d,"ops":[{"op":"move","piece":%q,"by":%s}]%s`, w, base, sofa, by, extra))
	}

	if got := result(t, call("", "office.get", w)); got["layout"] != nil || got["version"] != float64(0) {
		t.Fatalf("an office nobody drew: %v", got)
	}
	refusedRPC(t, moveSofa("", 0, "[0,0]", ""), "nobody has drawn")
	refusedRPC(t, call(worker, "office.offer", w+`,"layout":`+string(layout)), "role")
	result(t, call("", "office.offer", w+`,"layout":`+string(layout)))
	refusedRPC(t, call(stranger, "office.get", w), "not_self")

	refusedRPC(t, moveSofa(worker, 0, "[0,0]", ""), "arrange")
	refusedRPC(t, moveSofa("", 1, "[0,0]", ""), "version 0")
	if got := result(t, moveSofa("", 0, "[0,0]", `,"dry_run":true`)); got["change"] != nil {
		t.Fatalf("a dry run made a change: %v", got)
	}
	got := result(t, moveSofa("", 0, "[0,0]", `,"said":"  the sofa\nstays  "`))
	if got["version"] != float64(1) || got["change"] == nil {
		t.Fatalf("the founder's change: %v", got)
	}
	refusedRPC(t, call("", "office.offer", w+`,"layout":{"v":2}`), "layout.v is 1")
	if got := result(t, call("", "office.offer", w+`,"layout":`+string(layout))); got["said"] != "the office is kept as arranged" {
		t.Fatalf("an offer over an arranged office: %v", got)
	}
	if got := result(t, call("", "office.get", w)); got["arranged"] != true || got["version"] != float64(1) {
		t.Fatalf("an arranged office keeps its own layout: %v", got)
	}

	if err := team.SetRule(d, ws, team.RuleOfficeArrange, "team", "p1", 1); err != nil {
		t.Fatal(err)
	}
	mine := result(t, moveSofa(worker, 1, "[0,0]", ""))
	refusedRPC(t, call(worker, "office.undo", w+`,"change":1`), "only the owner")
	result(t, call(worker, "office.undo", fmt.Sprintf(`%s,"change":%v`, w, mine["change"])))
	list := result(t, call(worker, "office.changes", w))["changes"].([]any)
	if len(list) != 3 || list[2].(map[string]any)["said"] != "the sofa stays" || list[1].(map[string]any)["undone_by"] != list[0].(map[string]any)["id"] {
		t.Fatalf("changes: %v", list)
	}

	board := first(office(t, "roomy4"), "teamBoard").ID
	refusedRPC(t, call("", "office.change", fmt.Sprintf(`%s,"base":3,"ops":[{"op":"hang","piece":%q,"pin":{"kind":"picture","ref":"0123456789abcdef"}}]`, w, board)),
		"no such attachment")

	refusedRPC(t, call(worker, "office.reset", w), "role")
	result(t, call("", "office.reset", w))
	if got := result(t, call("", "office.get", w)); got["arranged"] != false || got["layout"] == nil || got["version"] != float64(4) {
		t.Fatalf("a reset office is drawn as offered: %v", got)
	}
	result(t, moveSofa("", 4, "[0,0]", ""))
	refusedRPC(t, call("", "office.undo", w+`,"change":1`), "reset since")

	desk := first(office(t, "roomy4"), "desk").ID // the desks after it move up a seat
	result(t, call("", "office.change", fmt.Sprintf(`%s,"base":5,"ops":[{"op":"remove","piece":%q}]`, w, desk)))
	last := result(t, call("", "office.changes", w))["changes"].([]any)[0].(map[string]any)
	if got, want := fmt.Sprint(last["pieces"]), fmt.Sprint([]any{map[string]any{"id": desk, "kind": "desk"}}); got != want {
		t.Fatalf("a removal names the piece it took away alone: %s, want %s", got, want)
	}
}

func TestADifferentOfferMovesTheVersionOnSoAChangeFromTheOldOneIsRefused(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp")
	call := caller(t, d, home)
	offer := func(name string) map[string]any {
		b, err := os.ReadFile("testdata/" + name + ".json")
		if err != nil {
			t.Fatal(err)
		}
		return call("", "office.offer", `"workspace":"w1","layout":`+string(b))
	}
	version := func() any { return result(t, call("", "office.get", `"workspace":"w1"`))["version"] }
	result(t, offer("roomy4"))
	result(t, offer("roomy4"))
	if v := version(); v != float64(0) {
		t.Fatalf("the same offer again moved the version to %v", v)
	}
	result(t, offer("compact3"))
	if v := version(); v != float64(1) {
		t.Fatalf("another offer: version %v", v)
	}
	refusedRPC(t, call("", "office.change", `"workspace":"w1","base":0,"ops":[{"op":"move","piece":"p1","by":[0,0]}]`), "version 1")
}

func TestAnArrangementSetAsideByAnotherLayoutComesBackAsItWasWithItsUndo(t *testing.T) {
	for _, hired := range []bool{false, true} {
		t.Run(fmt.Sprintf("hired between %v", hired), func(t *testing.T) {
			home := t.TempDir()
			d := teamtest.Seed(t, home, "gp", "gp/worker")
			call := caller(t, d, home)
			w := `"workspace":"w1"`
			read := func(name string) string {
				b, err := os.ReadFile("testdata/" + name + ".json")
				if err != nil {
					t.Fatal(err)
				}
				return string(b)
			}
			get := func() map[string]any { return result(t, call("", "office.get", w)) }
			sofa := first(office(t, "roomy4"), "sofa").ID
			refusedRPC(t, call("", "office.restore", w), "no arrangement")

			result(t, call("", "office.offer", w+`,"layout":`+read("roomy4")))
			moved := result(t, call("", "office.change", fmt.Sprintf(`%s,"base":0,"ops":[{"op":"move","piece":%q,"by":[0,0]}]`, w, sofa)))
			arranged := fmt.Sprint(get()["layout"])

			refusedRPC(t, call(teamtest.Key(t, home, "gp/worker"), "office.reset", w), "role")
			result(t, call("", "office.reset", w))
			result(t, call("", "office.offer", w+`,"layout":`+read("compact3")))
			if got := get(); got["arranged"] != false || got["aside"] != true || fmt.Sprint(got["layout"]) == arranged {
				t.Fatalf("another layout is drawn and the arrangement kept aside: %v", got)
			}
			refusedRPC(t, call("", "office.undo", fmt.Sprintf(`%s,"change":%v`, w, moved["change"])), "reset since")
			if hired {
				if _, err := d.Exec("INSERT INTO agents(workspace, name, owner, model, effort, created_at) VALUES(1, 'new', 'p1', 'sonnet', 'medium', 0)"); err != nil {
					t.Fatal(err)
				}
			}

			refusedRPC(t, call(teamtest.Key(t, home, "gp/worker"), "office.restore", w), "role")
			result(t, call("", "office.restore", w))
			if got := get(); got["arranged"] != true || got["aside"] != false || fmt.Sprint(got["layout"]) != arranged {
				t.Fatalf("the arrangement comes back as it was: %v", got)
			}
			refusedRPC(t, call("", "office.restore", w), "no arrangement")
			result(t, call("", "office.undo", fmt.Sprintf(`%s,"change":%v`, w, moved["change"])))
		})
	}
}

func TestOnlyTheLastArrangementResetIsKeptAsideAndNoneComesBackOverAnArrangedOffice(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp")
	call := caller(t, d, home)
	w := `"workspace":"w1"`
	layout, err := os.ReadFile("testdata/roomy4.json")
	if err != nil {
		t.Fatal(err)
	}
	get := func() map[string]any { return result(t, call("", "office.get", w)) }
	version := func() int { return int(get()["version"].(float64)) }
	sofa := first(office(t, "roomy4"), "sofa").ID
	move := func(by string) any {
		return result(t, call("", "office.change", fmt.Sprintf(`%s,"base":%d,"ops":[{"op":"move","piece":%q,"by":%s}]`, w, version(), sofa, by)))["change"]
	}
	result(t, call("", "office.offer", w+`,"layout":`+string(layout)))
	first := move("[0,0]")
	result(t, call("", "office.reset", w))
	second := move("[1,0]") // a change on the drawn office arranges it anew
	newer := fmt.Sprint(get()["layout"])
	refusedRPC(t, call("", "office.restore", w), "arranged now")
	result(t, call("", "office.reset", w))
	result(t, call("", "office.reset", w)) // nothing arranged: what is aside stays
	result(t, call("", "office.restore", w))
	if got := fmt.Sprint(get()["layout"]); got != newer {
		t.Fatalf("the last arrangement reset comes back: %s, want %s", got, newer)
	}
	refusedRPC(t, call("", "office.undo", fmt.Sprintf(`%s,"change":%v`, w, first)), "reset since")
	result(t, call("", "office.undo", fmt.Sprintf(`%s,"change":%v`, w, second)))
}
