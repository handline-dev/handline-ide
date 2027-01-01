package compose

import (
	"fmt"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/states"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
)

// The agent views' pass reads who works on which account once, however many agents wait at a wall: each one's holds, login and switch
// offer weigh the accounts, and reading their loads for each made the pass take seconds.
func TestTheAgentViewPassReadsTheAccountLoadsOnceForEveryWaitingAgent(t *testing.T) {
	p, _, _, _ := wired(t)
	acct := teamtest.Account(t, p.home, "a1")
	if err := team.SetAccountSplit(p.db, "p1", config.SplitAuto); err != nil { // by hand, a walled agent is offered no account
		t.Fatal(err)
	}
	for i := range 6 {
		name := fmt.Sprintf("walled/w%d", i)
		teamtest.Seed(t, p.home, name)
		agent := teamtest.Key(t, p.home, name)
		for _, err := range []error{
			db.SetAccount(p.db, agent, acct, "recorded"),
			sessiontest.Park(p.db, agent, states.Parked, db.Now()+3600, "", ""),
			sessiontest.Close(p.db, agent, ""),
			db.SetSwitch(p.db, db.AccountSwitch{Agent: agent, Cause: "usage", From: acct, Phase: db.SwitchWaiting, Since: db.Now()}),
		} {
			if err != nil {
				t.Fatal(err)
			}
		}
		// work waits for it, so a plan wants it moved and weighs every account
		if _, err := db.AddRequest(p.db, db.NewRequest{Requester: "p1", Target: agent, Body: "do the job", Kind: "task"}); err != nil {
			t.Fatal(err)
		}
	}
	const terminals = true
	av := p.agentView(cfgOf(p), terminals, tickUsage{p: p, u: p.LC.usage, roster: p.LC.roster})
	var reads atomic.Int64
	store.Trace(p.db, func(q string) {
		if strings.HasPrefix(q, "SELECT DISTINCT agent FROM token_calls") {
			reads.Add(1)
		}
	})
	defer store.Trace(p.db, func(string) {})
	for _, pass := range []struct {
		name string
		once bool
	}{{"each agent on its own", false}, {"one pass", true}} {
		reading := av.Reading
		if !pass.once {
			av.Reading = nil
		}
		reads.Store(0)
		if err := av.Refresh(); err != nil {
			t.Fatal(err)
		}
		av.Reading = reading
		t.Logf("%s: %d reads", pass.name, reads.Load())
		// each on its own reads them per agent, which shows the count sees the query
		if n := reads.Load(); pass.once && (n == 0 || n > 2) || !pass.once && n <= 2 {
			t.Fatalf("%s: the loads were read %d times", pass.name, n)
		}
	}
}
