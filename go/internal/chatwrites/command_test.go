package chatwrites

import (
	"database/sql"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/protocol/rpc"
)

type fakeRunner struct {
	db      *sql.DB
	refuse  error
	opened  []string
	stamped int64
	panes   map[string]term.PaneRun
}

func (f *fakeRunner) RunBeside(agent string) (func(dbpkg.Q, string, cmdruns.Block) (string, func(), error), error) {
	if f.refuse != nil {
		return nil, f.refuse
	}
	return func(q dbpkg.Q, command string, b cmdruns.Block) (string, func(), error) {
		f.opened = append(f.opened, b.String()+" "+command)
		f.stamped++
		_, err := cmdruns.StartWith(q, b, "%9", agent, command, 1000+f.stamped, nil)
		return "%9", func() {}, err
	}, nil
}

func (f *fakeRunner) SettleRuns() error {
	tail := func(string, int) []string { return []string{"make: *** [all] Error 2"} }
	return cmdruns.Settle(f.db, func() (map[string]term.PaneRun, func(string) bool) { return f.panes, nil }, 1004, cmdruns.Telling(tail))
}

// A person's ! message is kept but never delivered, even mid-turn: its command starts at once in a window beside the agent. A refusal keeps
// nothing, and a ! message goes alone.
func TestABangMessageRunsItsCommandAndIsNeverDelivered(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	runs := &fakeRunner{db: r.db}
	r.runs = runs
	s := r.server("")
	if err := sessiontest.Set(r.db, r.k("alice"), states.Running, 0, ""); err != nil {
		t.Fatal(err)
	}
	res := r.result(r.one(s, "chat.send", `{"agent":"alice","body":"! make test ","request_id":"b1"}`))
	rid := int64(res["request"].(float64))
	if res["terminal"] != "%9" || len(runs.opened) != 1 || runs.opened[0] != cmdruns.BangBlock(rid).String()+" make test" {
		t.Fatalf("%v opened %v", res, runs.opened)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'landed' AND body = '! make test' AND delivered_at IS NULL AND typed_at IS NULL", rid) != 1 {
		t.Fatal("kept as written and never delivered")
	}
	if got, _ := cmdruns.OfBlocks(r.db, cmdruns.Block{Message: rid}); len(got) != 1 || got[0].State != "running" {
		t.Fatalf("the run is the message's: %+v", got)
	}

	runs.refuse = rpc.Refused("no worktree", "state", "")
	r.refusedWith(r.one(s, "chat.send", `{"agent":"alice","body":"!ls","request_id":"b2"}`), "state")
	runs.refuse = nil
	for _, c := range []string{
		`{"agent":"alice","body":"!ls","parent":1,"request_id":"b3"}`,
		`{"agent":"alice","body":"!","request_id":"b4"}`,
	} {
		if e, _ := r.one(s, "chat.send", c)["error"].(map[string]any); e["data"].(map[string]any)["code"] != "bad_request" {
			t.Fatalf("%s: %v", c, e)
		}
	}
	if n := r.count("SELECT COUNT(*) FROM requests"); n != 1 || len(runs.opened) != 1 {
		t.Fatalf("a refused or bad ! message keeps nothing: %d rows, opened %v", n, runs.opened)
	}
	e, _ := r.one(s, "chat.send", `{"agent":"alice","body":"![shot](attachment:0000000000000000) look","request_id":"b5"}`)["error"].(map[string]any)
	if e["data"].(map[string]any)["what"] != "attachment" || len(runs.opened) != 1 {
		t.Fatalf("a message that starts with an image is no command: %v", e)
	}
}

// A ! message's run that ended is carried by the person's next message to the agent, once; its agent is told nothing as a say.
func TestABangRunsEndRidesOnTheNextMessageOnce(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	runs := &fakeRunner{db: r.db}
	r.runs = runs
	s := r.server("")
	rid := int64(r.result(r.one(s, "chat.send", `{"agent":"alice","body":"!make","request_id":"c1"}`))["request"].(float64))
	run, _ := cmdruns.OfBlocks(r.db, cmdruns.Block{Message: rid})
	runs.panes = map[string]term.PaneRun{"%9": {Tag: run[0].Tag(), Dead: true, Status: 2, DeadTime: 1003}} // ended, not settled yet
	next := int64(r.result(r.one(s, "chat.send", `{"agent":"alice","body":"why did it fail?","request_id":"c2"}`))["request"].(float64))
	after := int64(r.result(r.one(s, "chat.send", `{"agent":"alice","body":"and now?","request_id":"c3"}`))["request"].(float64))
	if n := r.count("SELECT COUNT(*) FROM requests WHERE requester = ?", dbpkg.NoticeRequester); n != 0 {
		t.Fatalf("told as a say: %d", n)
	}
	text, err := cmdruns.Carried(r.db, next)
	if err != nil || !strings.HasPrefix(text, "Before this, <@p1> ran in your worktree: `make`, exit 2\n") || !strings.HasSuffix(text, "\n<bash-stdout>\nmake: *** [all] Error 2\n</bash-stdout>") {
		t.Fatalf("%q %v", text, err)
	}
	if again, _ := cmdruns.Carried(r.db, after); again != "" {
		t.Fatalf("carried twice: %q", again)
	}
}
