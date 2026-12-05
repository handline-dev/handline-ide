package watcher

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/internal/reads"
)

func putProposal(t *testing.T, home, id, state string, created, at int64, extra string) {
	t.Helper()
	body := fmt.Sprintf("id: \"%s\"\nkind: retire\nagent: old\nrequested_by: boss\nwhy: \"idle\"\ncreated: %d\nstate: %s\n%s", id, created, state, extra)
	if at != 0 {
		body += fmt.Sprintf("applied: %d\n", at)
	}
	if err := os.MkdirAll(filepath.Join(home, "proposals"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "proposals", id+".yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func proposalRows(t *testing.T, l *stream.Log) []*stream.Event {
	t.Helper()
	got, err := l.Since(0, []string{"proposals"}, "", 100)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAProposalRaisedAndSettledIsToldOnceAndAFirstLookSaysNothing(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	putProposal(t, home, "0000000a", "proposed", 100, 0, "")
	h := &Proposals{Reads: &reads.Env{DB: d, Home: home}}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	if err := h.Scan(d, emit); err != nil || len(proposalRows(t, l)) != 0 {
		t.Fatalf("the first look said something: %v %v", err, proposalRows(t, l))
	}
	if err := h.Scan(d, emit); err != nil || len(proposalRows(t, l)) != 0 {
		t.Fatal("nothing changed")
	}
	putProposal(t, home, "0000000b", "proposed", 110, 0, "")
	h.Scan(d, emit)
	got := proposalRows(t, l)
	var data map[string]map[string]any
	if len(got) != 1 || got[0].Type != "proposal.raised" || *got[0].Agent != "old" || string(got[0].Target) != `{"id":"11","screen":"proposals"}` ||
		json.Unmarshal(got[0].Data, &data) != nil || data["proposal"]["id"] != float64(11) || data["proposal"]["state"] != "open" {
		t.Fatalf("%+v %s", got, got[0].Data)
	}
	putProposal(t, home, "0000000a", "rejected", 100, 120, "")
	h.Scan(d, emit)
	if got = proposalRows(t, l); len(got) != 2 || got[1].Type != "proposal.settled" || *got[1].Title == "" {
		t.Fatalf("%+v", got)
	}
	putProposal(t, home, "0000000b", "approved", 110, 130, "error: no room\n") // decided, but the apply failed
	h.Scan(d, emit)
	putProposal(t, home, "0000000b", "approved", 110, 140, "error: still no room\n") // the apply ran again and failed again
	h.Scan(d, emit)
	if got = proposalRows(t, l); len(got) != 4 || got[3].Type != "proposal.settled" {
		t.Fatalf("%d rows: %+v", len(got), got)
	}
	h.Scan(d, emit)
	if len(proposalRows(t, l)) != 4 {
		t.Fatal("repeated")
	}
}

func TestARestartsFirstLookIsSilentAboutWhatIsInTheStore(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	putProposal(t, home, "0000000a", "proposed", 100, 0, "")
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	(&Proposals{Reads: &reads.Env{DB: d, Home: home}}).Scan(d, emit)
	second := &Proposals{Reads: &reads.Env{DB: d, Home: home}} // the daemon started again
	if err := second.Scan(d, emit); err != nil || len(proposalRows(t, l)) != 0 {
		t.Fatalf("a restart repeated what was in the store: %v", proposalRows(t, l))
	}
}

func TestAFileOnlyChangeWakesTheLoop(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	putProposal(t, home, "0000000a", "proposed", 100, 0, "")
	look := &scanned{}
	w := &Watcher{DB: d, Emit: func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }, Log: func(string, ...any) {},
		Detectors: []Detector{&Proposals{Reads: &reads.Env{DB: d, Home: home}}, look}, Signature: ProposalSignature(home)}
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { w.Run(stop); close(done) }()
	firstLook(t, look)
	putProposal(t, home, "0000000b", "proposed", 110, 0, "") // no commit to the database at all
	for i := 0; i < 100 && len(proposalRows(t, l)) == 0; i++ {
		time.Sleep(20 * time.Millisecond)
	}
	close(stop)
	<-done
	if got := proposalRows(t, l); len(got) != 1 || got[0].Type != "proposal.raised" {
		t.Fatalf("%+v", got)
	}
}

func TestProposalEventsMatchTheRecordedRows(t *testing.T) {
	home := t.TempDir()
	now := int64(1_790_000_000) // fixed: the recorded rows carry the times
	decided := func(id, state string, created, at int64, extra string) {
		putProposal(t, home, id, state, created, 0, fmt.Sprintf("decided: %d\n%s", at, extra))
	}
	py, events := parity(t, func(d *sql.DB) Detector { return &Proposals{Reads: &reads.Env{DB: d, Home: home}} },
		func(func(string, ...any)) {
			putProposal(t, home, "0000000a", "proposed", now-100, 0, "")
			putProposal(t, home, "0000000c", "proposed", now-90, 0, "")
		},
		func(func(string, ...any)) {
			putProposal(t, home, "0000000b", "proposed", now-10, 0, "")
			decided("0000000a", "rejected", now-100, now-5, "")
			decided("0000000c", "approved", now-90, now-4, "error: no room\n")
			// one of each kind, raised: the diff and what is asked are the same words as recorded
			for i, f := range []string{ // 0x22 and 0x23 were link and unlink, which are gone
				0x20: "kind: add\nagent: new\nteam: eng\nmodel: opus\nvendor: codex\n",
				0x21: "kind: settings\nagent: w\nset.model: opus\nset.effort: high\n",
				0x24: "kind: team\nagent: eng\nrepo: r\nmembers: \"a,b\"\n",
				0x25: "kind: context\nagent: w\nset.ROLE.md: \"\\\"x\\\"\"\n",
				0x26: "kind: rename\nagent: a\nto: b\n",
				0x27: "kind: bundle\nagent: x\ni1.kind: retire\ni1.agent: old\ni2.kind: add\ni2.agent: new\n",
			} {
				if f != "" {
					putProposal(t, home, fmt.Sprintf("000000%02x", i), "proposed", now-int64(i-0x20), 0, f)
				}
			}
		})
	if len(py) != len(events) || len(py) != 9 {
		t.Fatalf("recorded %d rows, go wrote %d", len(py), len(events))
	}
	for i, e := range events {
		sameRow(t, i, py[i], e)
		if !same(py[i]["data"], e.Data) {
			t.Errorf("row %d data: want %v, got %s", i, py[i]["data"], e.Data)
		}
	}
}

func TestAProposalsTitleNamesItsAgent(t *testing.T) {
	d, l := rig(t)
	hire(t, d, "bob")
	home := t.TempDir()
	h := &Proposals{Reads: &reads.Env{DB: d, Home: home}}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	h.Scan(d, emit)
	if err := os.MkdirAll(filepath.Join(home, "proposals"), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "id: \"0000000c\"\nkind: retire\nagent: a1\nrequested_by: boss\nwhy: \"idle\"\ncreated: 100\nstate: proposed\n"
	if err := os.WriteFile(filepath.Join(home, "proposals", "0000000c.yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	h.Scan(d, emit)
	if got := proposalRows(t, l); len(got) != 1 || *got[0].Title != "retire @bob" {
		t.Fatalf("%+v", got)
	}
}

func TestARunningRunsLastLinesAndItsWaitForTypingAreToldAsTheyMove(t *testing.T) {
	d, l := rig(t)
	home := t.TempDir()
	putProposal(t, home, "0000000c", "applied", 100, 110, "")
	path := filepath.Join(home, "proposals", "0000000c.yaml")
	body, _ := os.ReadFile(path)
	run := strings.Replace(string(body), "kind: retire", "kind: run", 1) + "set.command: '\"sudo true\"'\nset.cwd: /tmp\n"
	if err := os.WriteFile(path, []byte(run), 0o644); err != nil {
		t.Fatal(err)
	}
	r, err := cmdruns.Start(d, cmdruns.ProposalBlock(0xc), "%9", "old", "sudo true", 111)
	if err != nil {
		t.Fatal(err)
	}
	screen := term.RunNow{Tail: []string{"==> Installing"}}
	asked := ""
	runNow := func(handle string, rows int) (term.RunNow, bool) { asked = fmt.Sprint(handle, " ", rows); return screen, true }
	h := &Proposals{Reads: &reads.Env{DB: d, Home: home, RunNow: runNow}, RunEvery: time.Nanosecond}
	emit := func(e stream.Entry) (*stream.Event, error) { return l.Append(e) }
	scan := func() {
		t.Helper()
		if err := h.Scan(d, emit); err != nil {
			t.Fatal(err)
		}
	}
	if h.Pending() {
		t.Fatal("nothing looked at yet")
	}
	scan()
	if !h.Pending() || asked != "%9 3" {
		t.Fatalf("a running run's window is looked at again: %v %q", h.Pending(), asked)
	}
	scan()
	if got := proposalRows(t, l); len(got) != 0 {
		t.Fatalf("the window did not move: %+v", got)
	}
	screen = term.RunNow{Tail: []string{"==> Installing", "Password:"}, Input: true}
	scan()
	got := proposalRows(t, l)
	var data map[string]map[string]any
	if len(got) != 1 || got[0].Type != "proposal.run" || json.Unmarshal(got[0].Data, &data) != nil {
		t.Fatalf("%+v", got)
	}
	// the event leaves the lines out, as the stream is kept; the read carries them
	if run, _ := data["proposal"]["run"].(map[string]any); run["tail"] != nil || run["input"] != true || run["state"] != "running" {
		t.Fatalf("%v", run)
	}
	if run, _ := h.Reads.ProposalList()[0]["run"].(map[string]any); fmt.Sprint(run["tail"]) != "[==> Installing Password:]" {
		t.Fatalf("%v", run)
	}
	// a look the host could not answer moves nothing
	failing := h.Reads.RunNow
	h.Reads.RunNow = func(string, int) (term.RunNow, bool) { return term.RunNow{}, false }
	scan()
	h.Reads.RunNow = failing
	scan()
	if got := proposalRows(t, l); len(got) != 1 {
		t.Fatalf("%+v", got)
	}
	// ended: told as a settle, with no window lines, and nothing is looked at any more
	if err := cmdruns.Replaced(d, r, term.PaneRun{Dead: true, DeadTime: 120}, 120, nil); err != nil {
		t.Fatal(err)
	}
	scan()
	got = proposalRows(t, l)
	if len(got) != 2 || got[1].Type != "proposal.settled" || strings.Contains(string(got[1].Data), "tail") || h.Pending() {
		t.Fatalf("%+v %s", got, got[len(got)-1].Data)
	}
}
