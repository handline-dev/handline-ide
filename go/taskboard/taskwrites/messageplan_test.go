package taskwrites

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

func TestMessageOfTurn(t *testing.T) {
	for _, tc := range []struct {
		name  string
		setup sqltext.SQL
		want  int64
	}{
		{"landed after stop", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','say',11,11,1)", 1},
		{"landed before stop", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','say',9,9,1)", 0},
		{"unlanded with prompt", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,typed_at,founder_auth) VALUES(1,'p1','manager','m','pending','say',11,11,1); INSERT INTO events(ts,agent,kind) VALUES(10,'manager','UserPromptSubmit')", 1},
		{"unlanded without prompt", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,typed_at,founder_auth) VALUES(1,'p1','manager','m','pending','say',11,11,1)", 0},
		{"another agent", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','other','m','landed','say',11,11,1)", 0},
		{"agent message", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'other','manager','m','landed','say',11,11,1)", 0},
		{"untrusted message", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','say',11,11,0)", 0},
		{"task message", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','task',11,11,1)", 0},
		{"stop failure", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','say',11,11,1); INSERT INTO events(ts,agent,kind) VALUES(12,'manager','StopFailure')", 0},
		{"newest", "INSERT INTO board_requests(id,requester,target,body,state,kind,ts,landed_at,founder_auth) VALUES(1,'p1','manager','m','landed','say',11,11,1),(2,'p1','manager','m','landed','say',12,12,1)", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			database, makeServer := discardEnv(t)
			makeServer("manager")
			exec(t, database, "INSERT INTO events(ts,agent,kind) VALUES(10,'manager','Stop')", tc.setup)
			tx, err := database.Begin()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = tx.Rollback() }()
			message, err := db.MessageOfTurn(tx, keyOf(database, "manager"))
			if err != nil {
				t.Fatal(err)
			}
			var got int64
			if message != nil {
				got = message.ID
			}
			if got != tc.want {
				t.Fatalf("message %d, want %d", got, tc.want)
			}
		})
	}
}
