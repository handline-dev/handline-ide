package taskwrites

// Asked is the answer to a handoff's ask. A refusal has OK false and its writes (a denied row) stand. After runs once the transaction has
// committed (the telling) and answers a line for the reply.
type Asked struct {
	OK    bool
	Msg   string
	RID   int64
	After func() string
	// Reask is a push that rewrote the founder's open question instead of putting a turn on: nothing moved.
	Reask bool
}

// AskReq is a task's delivery to be routed. Kind "" is the routing edge's own; NoCard keeps a request to the founder from raising a decision
// card (task.new opens its own task); Notify types the target after the commit, which a handoff leaves to HandedOver.
type AskReq struct {
	From, To, Body, Kind string
	NoCard, Notify       bool
	// System is the daemon's own step, such as the time box's handoff: no team edge is checked. Only code in the daemon sets it, never a caller.
	System bool
	Within func(rid int64) error
}

// Handover is a handoff that committed.
type Handover struct {
	Task         int64
	By, From, To string
	Title        string
	RID          int64
	WasCurrent   bool // the old owner held it as its current task
	Reserved     bool // the finish transaction already chose the caller's next task
	StopHelper   bool // the helper's agent took its task back
	Deferred     bool // the recipient is busy and a helper can take this work
	Freed        []string
	Retired      []func()
	After        func() string
}
