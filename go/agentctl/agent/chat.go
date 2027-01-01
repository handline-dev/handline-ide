package agent

import "errors"

// ErrAskHeld is why an ask's wait ends when the reader of its stream goes while the CLI still waits: the holder keeps the ask and
// gives it again to the next reader, so the ask has not ended.
var ErrAskHeld = errors.New("the stream's reader went; the holder gives the ask again")

// Chat is an agent CLI run headless: lines in on stdin, frames out on stdout, under a holder. Nil from ChatOf is a CLI with no Chat mode.
type Chat interface {
	// ChatArgv turns a terminal launch line into the headless one.
	ChatArgv(argv []string) []string
	// Init is the line that opens the session; Secret names its answer, which carries account details and is never kept.
	Init() (line []byte, secret string)
	// UserLine is a message from the person or a peer, under uuid, so the CLI's receipts name it.
	UserLine(uuid, text string) []byte
	// InterruptLine stops the running turn; StopTaskLine one piece of background work.
	InterruptLine(id string) []byte
	StopTaskLine(id, task string) []byte
	// Env is what the CLI's environment adds for a Chat session.
	Env() []string
	// Read takes from one frame only the fields an Event allows.
	Read(frame []byte) Event
	// Answer is the line that answers an Ask.
	Answer(ask Event, a AskAnswer) []byte
	// Unserved answers any other request as not served, so the CLI never waits on it.
	Unserved(req Event) []byte
}

// ChatOf is a's Chat mode, nil when it has none.
func ChatOf(a Agent) Chat {
	c, _ := a.(Chat)
	return c
}

// ChatOnly reports a runtime that has no interactive terminal mode.
func ChatOnly(a Agent) bool {
	chatOnly, ok := a.(interface{ ChatOnly() bool })
	return ok && chatOnly.ChatOnly()
}

// Row is a chat transcript event produced directly by a structured session.
type Row struct {
	Kind string
	Body map[string]any
}

// ChatRows extracts complete transcript rows from a single holder record.
type ChatRows interface {
	Rows(frame []byte) []Row
}

// Usage is a completed turn's token usage, identified by session and message.
type Usage struct {
	Session, Request, Model                        string
	Started                                        int64
	Input, Output, CacheRead, CacheWrite, Thinking int64
	ReportedUSD                                    *float64
}

// ChatUsage extracts completed-turn usage from a holder record.
type ChatUsage interface {
	Usage(frame []byte) (Usage, bool)
}

// EventKind is what a frame says.
type EventKind int

const (
	EventOther EventKind = iota
	// EventInit is the session's start: SessionID.
	EventInit
	// EventCommand is a message's progress: UUID and State (queued, started, completed, cancelled, discarded, refused).
	EventCommand
	// EventEcho is a message the CLI has taken into the conversation: UUID.
	EventEcho
	// EventResult is a turn's end: IsError and Subtype.
	EventResult
	// EventAsk is the CLI waiting on the host to allow a tool: Request (to answer it), Tool and Input.
	EventAsk
	// EventCancel is the CLI no longer waiting on the request it made: Request.
	EventCancel
	// EventRequest is any other request the CLI makes of the host: Request.
	EventRequest
	// EventState is the session running a turn or idle: State.
	EventState
	// EventBackground is the whole list of background work still running: Tasks.
	EventBackground
	// EventLimit is the account's usage limit as the CLI last heard it: Limit.
	EventLimit
)

// AskAnswer is the host's answer to an Ask: Allow with Input as the tool runs it (the ask's own when nil) and Rules the running
// session keeps allowing; or no, with Message as the model reads it.
type AskAnswer struct {
	Allow   bool
	Message string
	Input   map[string]any
	Rules   []Rule
}

// Rule is an allow rule for one tool: Content is its pattern, as Tool(Content).
type Rule struct{ Tool, Content string }

// Task is one piece of background work.
type Task struct{ ID, Description string }

// Limit is a usage window's standing: Blocked once the account is at it, until ResetsAt (unix seconds, 0 unknown).
type Limit struct {
	Blocked  bool
	Window   string
	ResetsAt int64
}

// Event is a frame by allowlist: nothing else is taken from it.
type Event struct {
	Kind      EventKind
	SessionID string
	Start     string
	UUID      string
	State     string
	Subtype   string
	IsError   bool
	Request   string
	Tool      string
	Input     map[string]any
	Tasks     []Task
	Limit     Limit
}
