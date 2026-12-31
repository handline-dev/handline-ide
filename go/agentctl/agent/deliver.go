package agent

import (
	"errors"

	"github.com/handline/handline/go/agentctl/delivery"
)

// ErrNoSession is the answer of a DeliverEnv.Where for an agent with no live session.
var ErrNoSession = errors.New("no live session")

// ErrWriting is returned when a queued message is already being typed.
var ErrWriting = errors.New("the message is being typed")

// Port is how messages reach an agent's session: the supervisor's one send path asks only this.
type Port interface {
	// Structured says whether agent runs as a structured session: its kind, not whether the process is up.
	Structured(agent string) bool
	// Live says whether the agent's session is open and can be written to.
	Live(agent string) bool
	// Send delivers text under the operation id. The same op twice writes once and answers the first receipt. Now joins a running turn;
	// Queue is held until the turn ends. An error means nothing was written.
	Send(agent, op, text string, d delivery.Delivery) (delivery.Receipt, error)
	// Withdraw takes back a message still held behind a turn; ok is whether it was (also on a repeat). Promote writes a held message now.
	Withdraw(agent, op string) (delivery.Receipt, bool, error)
	Promote(agent, op string) (delivery.Receipt, error)
}

// Place is where an agent's session runs: the account's config dir and the worktree, and which processes may be the session's own.
type Place struct {
	Config, Cwd string
	Alive       func(pid int) bool
	// Hooks is set when the session runs on another device: it has no folder or transcript here, only what its own hooks tell.
	Hooks *PromptHooks
}

// PromptHooks is the record of the prompts a session on another device took, as its UserPromptSubmit hooks told the main computer.
type PromptHooks struct {
	// Mark is where the record stands now. After is the prompts recorded after a mark, oldest first.
	Mark  func() (int64, error)
	After func(mark int64) ([]Prompt, error)
}

// Prompt is one recorded prompt: its place in the record and its length in characters (the hook never keeps the text).
type Prompt struct {
	ID     int64
	Length int
}

// Elsewhere is whether the session runs on another device.
func (p Place) Elsewhere() bool { return p.Hooks != nil }

// DeliverEnv is what the daemon knows that delivering needs; the CLI turns it into its way of getting a message in.
type DeliverEnv struct {
	// Where is the agent's session place, ErrNoSession when it has none.
	Where func(agent string) (Place, error)
	// From names who wrote the message op to agent; "" is the daemon.
	From func(agent, op string) string
	// OnDelivered is called once the session shows op; OnFailed when it did not (written says whether it may have been written).
	// OnFailed is never called on the goroutine executing Send.
	OnDelivered func(agent, op string)
	OnFailed    func(agent, op, why string, written bool)
	// Typed says op is typed into the agent's terminal instead. Typeable is "" when it may be now, else why not; TypeIn types text
	// there and presses Enter.
	Typed    func(agent, op string) bool
	Typeable func(agent string) string
	TypeIn   func(agent, text string) error
	// TurnIdle reports that the session is between turns.
	TurnIdle func(agent string) bool
	// WriteHeld records the start and outcome of writing an operation that was queued.
	WriteHeld func(agent, op string, write func() error) error
}
