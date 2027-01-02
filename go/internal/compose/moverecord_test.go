package compose

import (
	"errors"
	"os"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/sessionstate"
	"github.com/handline/handline/go/data/sessionstate/sessiontest"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type moveRecordHandoff struct {
	lifecycle.HandoffPort
	err error
}

func (h moveRecordHandoff) Record(q db.Q, agent, session string) ([]string, error) {
	if h.err != nil {
		return nil, h.err
	}
	return nil, db.SetHandoff(q, agent, "record of "+session)
}

func TestMovingAClosedAgentKeepsItsConversationRecord(t *testing.T) {
	for _, fails := range []bool{false, true} {
		t.Run(map[bool]string{false: "record kept", true: "record failed"}[fails], func(t *testing.T) {
			terminal := newFakeTerminals()
			p, lc, _, _ := wiredWith(t, terminal)
			agent := teamtest.Key(t, p.home, "alice")
			config, err := team.AccountConfigDir(p.home, teamtest.Account(t, p.home, "a1"))
			if err != nil {
				t.Fatal(err)
			}
			terminal.running = "claude"
			terminal.panePid = map[string]int{"%1": os.Getpid()}
			var openedPrompt string
			terminal.started = func(cwd string) {
				wakeSessionRecordIn(t, p.db, agent, config)(cwd)
				if _, path, found := strings.Cut(terminal.opened[len(terminal.opened)-1], "--prompt-file "); found {
					body, _ := os.ReadFile(strings.Fields(path)[0])
					openedPrompt = string(body)
				}
			}
			if err := sessiontest.Close(p.db, agent, "session-before-move"); err != nil {
				t.Fatal(err)
			}
			var failure error
			if fails {
				failure = errors.New("record unavailable")
			}
			lc.Manager.Handoff = moveRecordHandoff{HandoffPort: lc.Manager.Handoff, err: failure}
			held := proposalwrites.HeldPorts{Alive: func(string) bool { return false }, Idle: func(string) bool { return true }}
			p.held.Store(&held)
			registry := nodes.New(p.db, p.home)
			registry.Self = "main"
			ports := &taskMovePorts{p: p, reg: registry, placer: moveTestPlacer{}}
			plan := taskmove.Plan{Agent: agent, Move: taskwrites.DeviceMove{From: "main", To: "other"}}
			release, err := ports.Drain(plan, func() error { return nil })
			if release != nil {
				defer func() {
					if release != nil {
						release()
					}
				}()
			}
			if fails {
				if err == nil {
					t.Fatal("move accepted a failed record")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if err := sessionstate.ForgetConversation(p.db, agent); err != nil {
				t.Fatal(err)
			}
			record, err := db.GetHandoff(p.db, agent)
			if err != nil || record != "record of session-before-move" {
				t.Fatalf("record %q: %v", record, err)
			}
			release()
			release = nil
			if ok, said, err := lc.Manager.WakeAgent(agent, lifecycle.WakeOpts{Force: true}); err != nil || !ok {
				t.Fatalf("wake: %v %q %v", ok, said, err)
			}
			if !strings.Contains(openedPrompt, "handoff is in your system prompt") {
				t.Fatalf("new session was not told about its handoff: %q", openedPrompt)
			}
		})
	}
}
