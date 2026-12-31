package db_test

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
)

func TestATakenOverBoardHoldsNoStart(t *testing.T) {
	board := storetest.Open(t)
	storetest.Exec(t, board, "INSERT INTO agent_state(agent, state, updated, start_token) VALUES('a1', 'IDLE', 1, 'token')")
	if err := db.EndStartTokens(board); err != nil {
		t.Fatal(err)
	}
	var held int
	if err := board.QueryRow("SELECT COUNT(*) FROM agent_state WHERE start_token IS NOT NULL").Scan(&held); err != nil || held != 0 {
		t.Fatalf("%d starts left: %v", held, err)
	}
}
