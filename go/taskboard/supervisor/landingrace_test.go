package supervisor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
)

func TestLandingSweepKeepsAConcurrentTypingOrEcho(t *testing.T) {
	for _, test := range []struct {
		name, change string
		shown        bool
	}{
		{"retyped, old transcript empty", "retype", false},
		{"echo landed", "echo", true},
		{"only a launch changed", "launch", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := newRig(t)
			agent := r.k("bob")
			r.agentUp(agent)
			r.must(db.SetAccount(r.DB, agent, "acct", "recorded"))
			r.sessions.live = "old"
			path := filepath.Join(r.home, "old.jsonl")
			r.sessions.transcripts = map[string]string{"old": path}
			rid := r.ask(r.k("alice"), agent, "work", "ask")
			r.wroteInto(rid, "old")
			r.must(db.SetCursor(r.DB, "notify:"+agent, rid))
			row, err := db.GetRequest(r.DB, rid)
			r.must(err)
			var content []byte
			if test.shown {
				line, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": row.Name(r.DB) + " from alice, waiting for you:\nwork"}})
				r.must(err)
				content = append(line, '\n')
			}
			r.must(os.WriteFile(path, content, 0o600))
			r.clock += LandingWaitS + 1
			r.sessions.onFind = func() {
				r.sessions.onFind = nil
				switch test.change {
				case "retype":
					r.clock++
					r.must(db.MarkUnsent(r.DB, db.RequestOp(rid)))
					r.wroteInto(rid, "new")
					r.must(db.SetCursor(r.DB, "notify:"+agent, rid))
				case "echo":
					r.must(db.MarkLanded(r.DB, rid))
				case "launch":
					must(db.AddEvent(r.DB, agent, "launching", db.KV{K: "prepared_before", V: 0}))
				}
			}
			r.must(r.LandingSweep(r.DB, agent))
			row, err = db.GetRequest(r.DB, rid)
			r.must(err)
			var events int
			r.must(r.DB.QueryRow("SELECT COUNT(*) FROM events WHERE agent=? AND kind IN ('landed','retyped')", agent).Scan(&events))
			switch test.change {
			case "retype":
				cursor, err := db.Cursor(r.DB, "notify:"+agent)
				if err != nil || row.State != "queued" || row.TypedSess.String != "new" || !row.TypedAt.Valid || cursor != rid || events != 0 {
					t.Fatalf("row=%+v cursor=%d events=%d err=%v", row, cursor, events, err)
				}
				newPath := filepath.Join(r.home, "new.jsonl")
				line, err := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"content": row.Name(r.DB) + " from alice, waiting for you:\nwork"}})
				r.must(err)
				r.must(os.WriteFile(newPath, append(line, '\n'), 0o600))
				r.sessions.live = "new"
				r.sessions.transcripts["new"] = newPath
				r.must(r.LandingSweep(r.DB, agent))
				row, err = db.GetRequest(r.DB, rid)
				if err != nil || row.State != "landed" {
					t.Fatalf("next sweep: row=%+v err=%v", row, err)
				}
			case "echo":
				if row.State != "landed" || events != 0 {
					t.Fatalf("row=%+v events=%d", row, events)
				}
			case "launch":
				if row.State != "landed" || events != 1 {
					t.Fatalf("row=%+v events=%d", row, events)
				}
			}
		})
	}
}
