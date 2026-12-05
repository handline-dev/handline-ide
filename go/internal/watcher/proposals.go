package watcher

import (
	"database/sql"
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/internal/reads"
)

// Proposals is the proposals topic: a proposal raised (proposal.raised: it appeared open), and one that left open (decided, withdrawn) or whose apply ran
// again (proposal.settled), and a running run whose window's last lines or wait for typing moved (proposal.run). The store is files, so
// the watcher's change check also looks at ProposalSignature; a running run's window is looked at every RunEvery. Its first look says
// nothing.
type Proposals struct {
	Reads *reads.Env
	// RunEvery is how often a running run's window is looked at; 0 is every 2 s.
	RunEvery time.Duration
	seen     map[int64]string
	shown    map[int64]string // a running run's window as the last look saw it
	running  bool
	at       time.Time
}

// Pending is whether a run proposal's run was running at the last look, and RunEvery has passed since.
func (h *Proposals) Pending() bool {
	every := h.RunEvery
	if every == 0 {
		every = 2 * time.Second
	}
	return h.running && time.Since(h.at) >= every
}

func (*Proposals) Name() string { return "proposals" }

// Tables is meta, where a run proposal's run is kept; the proposals themselves are files, which the Watcher's Signature
// (ProposalSignature) watches.
func (*Proposals) Tables() []string { return []string{"meta"} }

// ProposalSignature is whether the store changed, as reads.ProposalSignature tells it.
func ProposalSignature(home string) func() string {
	return func() string { return reads.ProposalSignature(home) }
}

// key is what a change in a proposal is told from: its state, when it settled, its error and a run proposal's run.
func key(w map[string]any) string {
	run, _ := w["run"].(map[string]any)
	return fmt.Sprint(w["state"], "|", w["settled"], "|", w["error"], "|", run["state"], "|", run["terminal"])
}

// shownKey is what a running run's window shows: its last lines and whether it waits for typing.
func shownKey(w map[string]any) string {
	run, _ := w["run"].(map[string]any)
	return fmt.Sprintf("%q|%v", run["tail"], run["input"])
}

func (h *Proposals) Scan(q *sql.DB, emit Emit) error {
	now := map[int64]map[string]any{}
	ids := []int64{}
	for _, w := range h.Reads.ProposalList() {
		id := w["id"].(int64)
		now[id] = w
		ids = append(ids, id)
	}
	before, shownBefore := h.seen, h.shown
	h.seen, h.shown, h.running, h.at = map[int64]string{}, map[int64]string{}, false, time.Now()
	for id, w := range now {
		h.seen[id], h.shown[id] = key(w), shownKey(w)
		if run, _ := w["run"].(map[string]any); run["state"] == "running" {
			h.running = true
			if _, read := run["tail"]; !read { // the host could not say this time: what it said last stands
				h.shown[id] = shownBefore[id]
			}
		}
	}
	if before == nil {
		return nil
	}
	slices.Sort(ids)
	for _, id := range ids {
		w := now[id]
		was, had := before[id]
		moved := !had || was != key(w)
		if !moved && shownBefore[id] == h.shown[id] {
			continue
		}
		var typ string
		switch {
		case !moved:
			typ = "proposal.run"
		case !had && w["state"] == "open":
			typ = "proposal.raised"
		case w["state"] == "open":
			continue
		default:
			typ = "proposal.settled"
		}
		agent := ""
		if w["kind"] != "bundle" {
			agent, _ = w["agent"].(string)
		}
		title, _ := w["title"].(string)
		title = named(q, title)
		// An event carries the proposal without its changes: those, whole file texts, are proposal.list's alone.
		// Nor a running run's window lines: the stream is kept, and a client reads them with the proposal.
		w = maps.Clone(w)
		delete(w, "changes")
		if run, ok := w["run"].(map[string]any); ok {
			run = maps.Clone(run)
			delete(run, "tail")
			w["run"] = run
		}
		if _, err := emit(stream.Entry{Topic: "proposals", Type: typ, Data: map[string]any{"proposal": w}, Agent: agent, Title: title,
			Target: map[string]any{"screen": "proposals", "id": fmt.Sprint(id)}}); err != nil {
			return err
		}
	}
	return nil
}
