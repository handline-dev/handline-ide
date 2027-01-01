package team

import (
	"database/sql"
	"errors"
	"fmt"
)

// JoinState is where a person is on the way into the team and out of it. The drawing is in docs/design/people-workspaces.md and a test
// holds it to personSteps. Only StepPerson writes the column.
type JoinState string

const (
	StateMakingLink JoinState = "making_link" // asked the account server for the invite link
	StateLinkFailed JoinState = "failed"      // it gave none: the reason is kept with the row
	StateInvited    JoinState = "invited"     // the link works until invite_expires_at
	StateAccepted   JoinState = "accepted"    // accepted at the link; their first device has yet to join
	StateJoined     JoinState = "joined"      // in the team
	StateExpired    JoinState = "expired"     // the link ran out
	StateRemoving   JoinState = "removing"    // off the board; the account server has yet to take it
	StateRemoved    JoinState = "removed"     // off the board and the account server
)

// PersonEvent is what happens to a person.
type PersonEvent string

const (
	EventLinkMade        PersonEvent = "link_made"         // the account server made the link, which works until Step.Until
	EventLinkFailed      PersonEvent = "link_failed"       // it did not: Step.Reason says why
	EventTryAgain        PersonEvent = "try_again"         // a link is asked for again after a failure
	EventNewLink         PersonEvent = "new_link"          // a link is asked for again after it ran out
	EventAccepted        PersonEvent = "accepted"          // the person accepted at the link
	EventExpired         PersonEvent = "expired"           // the link's time passed
	EventJoined          PersonEvent = "joined"            // their first device joined
	EventRemove          PersonEvent = "remove"            // Cancel, removed, or left
	EventRemovalRetry    PersonEvent = "removal_retry"     // the account server did not take the removal: Step.Reason says why, Step.RetryAt when to ask again
	EventRemovedAtServer PersonEvent = "removed_at_server" // the account server has taken it
)

// PersonStates and PersonEvents list every one, for the test over each pair.
var (
	PersonStates = []JoinState{StateMakingLink, StateLinkFailed, StateInvited, StateAccepted, StateJoined, StateExpired, StateRemoving, StateRemoved}
	PersonEvents = []PersonEvent{EventLinkMade, EventLinkFailed, EventTryAgain, EventNewLink, EventAccepted, EventExpired, EventJoined,
		EventRemove, EventRemovalRetry, EventRemovedAtServer}
)

type personStep struct {
	from  JoinState
	event PersonEvent
}

// personSteps is each step a person takes: the state after an event in a state. A pair not here is refused (ErrNoStep).
var personSteps = map[personStep]JoinState{
	{StateMakingLink, EventLinkMade}:      StateInvited,
	{StateMakingLink, EventLinkFailed}:    StateLinkFailed,
	{StateLinkFailed, EventTryAgain}:      StateMakingLink,
	{StateLinkFailed, EventRemove}:        StateRemoved, // nothing was made at the account server
	{StateInvited, EventLinkMade}:         StateInvited, // a link given again
	{StateInvited, EventAccepted}:         StateAccepted,
	{StateInvited, EventExpired}:          StateExpired,
	{StateInvited, EventRemove}:           StateRemoving,
	{StateExpired, EventNewLink}:          StateMakingLink,
	{StateExpired, EventRemove}:           StateRemoving,
	{StateAccepted, EventJoined}:          StateJoined,
	{StateAccepted, EventRemove}:          StateRemoving,
	{StateJoined, EventRemove}:            StateRemoving,
	{StateRemoving, EventRemovalRetry}:    StateRemoving,
	{StateRemoving, EventRemovedAtServer}: StateRemoved,
}

// PersonStepEdges is the steps as "from event to" lines, for the test that holds the drawing to them.
func PersonStepEdges() []string {
	var edges []string
	for _, from := range PersonStates {
		for _, ev := range PersonEvents {
			if to, ok := personSteps[personStep{from, ev}]; ok {
				edges = append(edges, fmt.Sprintf("%s %s %s", from, ev, to))
			}
		}
	}
	return edges
}

// ErrNoStep is an event the person's state has no step for, or a state that moved since it was read.
var ErrNoStep = errors.New("no such step")

// Step is what goes with an event.
type Step struct {
	Until   int64  // EventLinkMade: when the link stops working (unix seconds)
	Reason  string // EventLinkFailed and EventRemovalRetry
	Now     int64  // EventRemove: when they left the board
	RetryAt int64  // EventRemovalRetry: when the account server is asked again
}

// StepPerson takes person id through event and answers the state it is in after it. It refuses (ErrNoStep) an event the state has no
// step for, or when the state changed since it was read. Entering a state clears what belonged to the last one.
func StepPerson(q PeopleQ, id int64, event PersonEvent, with Step) (JoinState, error) {
	from, err := StateOf(q, id)
	if err != nil {
		return "", err
	}
	to, ok := personSteps[personStep{from, event}]
	if !ok {
		return from, fmt.Errorf("%w: %s at %s", ErrNoStep, event, from)
	}
	// Each step says what the new state keeps; the rest of what the last one held goes.
	var reason, retry, removedAt any
	var until any
	setUntil := true // every step but these leaves the link's time as it is
	switch event {
	case EventAccepted, EventExpired, EventLinkFailed, EventRemovalRetry, EventRemovedAtServer:
		setUntil = false
	}
	switch event {
	case EventLinkMade:
		until = with.Until
	case EventLinkFailed:
		reason = with.Reason
	case EventRemovalRetry:
		reason, retry = with.Reason, with.RetryAt
	case EventRemove:
		removedAt = with.Now
		if from != StateLinkFailed {
			retry = with.Now
		}
	}
	res, err := q.ExecContext(bg, `UPDATE people SET join_state = ?1, join_reason = ?2, retry_at = ?3, removed_at = COALESCE(?4, removed_at),
		invite_expires_at = CASE WHEN ?5 THEN ?6 ELSE invite_expires_at END WHERE id = ?7 AND join_state = ?8`, to, reason, retry, removedAt, setUntil, until, id, from)
	if err != nil {
		return from, err
	}
	if n, err := res.RowsAffected(); err != nil {
		return from, err
	} else if n == 0 {
		return from, fmt.Errorf("%w: %s at %s: the state moved", ErrNoStep, event, from)
	}
	return to, nil
}

// StateOf is person id's state; ErrNoPerson when there is no such row.
func StateOf(q PeopleQ, id int64) (JoinState, error) {
	var s JoinState
	if err := q.QueryRowContext(bg, "SELECT join_state FROM people WHERE id = ?", id).Scan(&s); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrNoPerson
		}
		return "", err
	}
	return s, nil
}

// InviteOpen is whether the person's invite can still be accepted or joined through: invited, or accepted and not yet joined.
func (s JoinState) InviteOpen() bool { return s == StateInvited || s == StateAccepted }

// NeedsLink is whether the person's invite has no link that works and a new one can be asked for: none could be made, or it ran out.
func (s JoinState) NeedsLink() bool { return s == StateLinkFailed || s == StateExpired }

// OnBoard is whether the person is on the board: not removing and not removed.
func (s JoinState) OnBoard() bool { return s != StateRemoving && s != StateRemoved }
