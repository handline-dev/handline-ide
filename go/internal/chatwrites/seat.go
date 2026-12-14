package chatwrites

import (
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// seatFor is the seat of agent the caller of c talks with: a person's own seat of it, made on first use, which keeps their chat and runs on
// their accounts; the agent itself for its owner and for anyone else (team.SeatFor).
func (w *writes) seatFor(c *rpc.Conn, agent string) (string, error) {
	person, err := team.ActsFor(w.e.DB, c.Caller.Actor())
	if err != nil {
		return "", err
	}
	return team.SeatFor(w.e.DB, agent, person, time.Now().Unix())
}
