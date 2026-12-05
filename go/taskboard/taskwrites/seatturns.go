package taskwrites

import (
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/taskboard/attachments"
)

// A seat at work speaks only to its agent: what it writes on its task goes to the agent alone, which answers what it can and puts the
// person on only what it cannot. The agent is the one voice on the task.

// seatAgent is the agent `by` stands in for while it is at work on task tid; "" for anyone else.
func seatAgent(tx *sql.Tx, by string, tid int64) (string, error) {
	if actor.IsPerson(by) {
		return "", nil
	}
	origin, err := paths.StandsInFor(tx, by)
	if err != nil || origin == "" {
		return "", err
	}
	if at, err := team.HiredFor(tx, by); err != nil || at != tid {
		return "", err
	}
	return origin, nil
}

// seatNote is a seat's comment on its task turned into a note to its agent: no comment is written. One that hands a turn while the seat
// acts on the task puts the turn on the agent, its ask the note; any other goes as a message. The images go with the note's message.
type seatNote struct {
	pushed Handover
	asked  *Asked
	turned bool
}

// noteToAgent writes a seat's note to origin: body is its text with its file lines, to the turn it named ("" none), later the person a
// later step was for.
func noteToAgent(tx *sql.Tx, tell Teller, store *attachments.Store, files []attachments.Info, tid int64, seat, origin, body, to, later, onPass, evidence string) (*seatNote, string, error) {
	if tell == nil {
		return nil, "", fmt.Errorf("a temp's note needs the supervisor to reach its agent")
	}
	n := &seatNote{}
	acting, err := db.Acting(tx, tid)
	if err != nil {
		return nil, "", err
	}
	in, err := db.InStack(tx, tid, origin)
	if err != nil {
		return nil, "", err
	}
	if to != "" && acting == seat && !in {
		if n.pushed, n.asked, err = pushTurn(tx, tell, tid, seat, origin, SeatAskLine(tid, origin, to, body), 0, onPass, evidence); err != nil {
			return nil, "", err
		}
		n.turned = true
	} else {
		asked := to
		if asked == "" {
			asked = later
		}
		line := SeatNoteLine(tid, asked, body)
		if waits, err := db.SeatAskOpen(tx, origin, tid); err != nil {
			return nil, "", err
		} else if waits {
			line = SeatAnswerLine(tid, asked, body)
		}
		if n.asked, err = tell.SeatNote(tx, seat, origin, line); err != nil {
			return nil, "", err
		}
	}
	if !n.asked.OK {
		return nil, "", refusal(n.asked.Msg)
	}
	if err := store.CarryAll(tx, n.asked.RID, files); err != nil {
		return nil, "", err
	}
	said := fmt.Sprintf("kept off T%d: only %s, the agent you stand in for, speaks on it while you hold it. Your words went to it alone", tid, addr.Ref(origin))
	switch {
	case n.turned:
		said += fmt.Sprintf(", with T%d's turn: it answers you, or asks the founder and their answer comes back to you", tid)
	case to != "":
		said += fmt.Sprintf("; no turn moved, as you do not act on T%d now or %s already has a turn on it", tid, addr.Ref(origin))
	}
	return n, said, nil
}

// after tells what the note wrote once it has committed, and answers the lines the reply adds.
func (n *seatNote) after(tell Teller) string {
	if !n.turned {
		n.asked.After()
		return ""
	}
	n.pushed.After = n.asked.After
	return tell.HandedOver(n.pushed)
}

const answerSelf = "Answer it yourself whenever the task, your own record and memory, the team rules or the founder's own words settle it"

const askFounder = "Put the founder on T%d only for a decision or a look only they can give: one comment, " +
	"`hl task comment T%d add \"<the decision and what you recommend>\" --turn human`, with `--attach <path>` for any of its files they must see; " +
	"their answer goes to your temp."

// SeatAskLine is what an agent is typed with the turn its seat on task tid hands it: the whole question, then how to answer it.
func SeatAskLine(tid int64, origin, asked, question string) string {
	who := "you"
	switch {
	case actor.IsPerson(asked):
		who = "the founder"
	case asked != origin:
		who = addr.Ref(asked)
	}
	return fmt.Sprintf("Your temp on T%d asks %s; it reaches you only, and the founder sees none of it:\n\n%s\n\n"+answerSelf+
		": `hl task pass T%d \"<answer>\"` gives the task back to your temp with your answer. "+askFounder,
		tid, who, textsafe.Lines(question), tid, tid, tid)
}

// SeatNoteLine is what an agent is told of a note its seat on task tid wrote there with no turn it can take: the words, then what to do.
func SeatNoteLine(tid int64, asked, words string) string {
	return seatNoteText(tid, asked, words, fmt.Sprintf("If it asks something, answer your temp with a comment on T%d. "+
		"Write on T%d yourself only what the founder must hear or decide.", tid, tid))
}

// SeatAnswerLine is SeatNoteLine while a comment of the founder's on task tid waits for the agent's answer.
func SeatAnswerLine(tid int64, asked, words string) string {
	return seatNoteText(tid, asked, words, fmt.Sprintf("Answer the founder on T%d in one comment: `hl task comment T%d add \"...\"`.", tid, tid))
}

func seatNoteText(tid int64, asked, words, then string) string {
	to := ""
	if actor.IsPerson(asked) {
		to = " for the founder"
	}
	return fmt.Sprintf("Your temp on T%d writes on it%s; it reaches you only, and the founder sees none of it:\n\n%s\n\n%s",
		tid, to, textsafe.Lines(words), then)
}

// seatTurn is where a turn `by` puts on task tid goes, and what it is typed: to and ask unchanged, but a seat at work asking a person on a
// task it is not at work on asks its agent instead. drop is the agent's own turn to take out once the person's is on: the agent passing
// its seat's question to the person, so the person's answer goes back to the seat.
func seatTurn(tx *sql.Tx, tid int64, by, to, ask string) (newTo, newAsk, drop string, err error) {
	if !actor.IsPerson(to) || actor.IsPerson(by) {
		return to, ask, "", nil
	}
	turns, err := db.Turns(tx, tid)
	if err != nil {
		return "", "", "", err
	}
	t, err := getTask(tx, tid)
	if err != nil || t == nil || len(turns) > 0 && actor.IsPerson(turns[len(turns)-1].Agent) {
		return to, ask, "", err // the person's turn is on already: asking again rewrites it
	}
	origin, err := paths.StandsInFor(tx, by)
	if err != nil {
		return "", "", "", err
	}
	if origin != "" {
		return origin, SeatAskLine(tid, origin, to, ask), "", nil
	}
	if len(turns) == 0 {
		return to, ask, "", nil
	}
	base, err := stackBase(tx, t)
	if err != nil {
		return "", "", "", err
	}
	top, below := turns[len(turns)-1], Below(turns, base)
	if top.Agent != by || top.By != below || top.OnPass != "" { // only the turn its seat's question put on it
		return to, ask, "", nil
	}
	if stands, err := paths.StandsInFor(tx, below); err != nil || stands != by {
		return to, ask, "", err
	}
	return to, ask, by, nil
}

// dropRelay takes agent's turn out from under the person's it just put on task tid, so the person's answer goes back to its seat below.
func dropRelay(tx *sql.Tx, tid int64, agent, to string) error {
	return db.DropTurn(tx, tid, agent, db.TurnPass, "asked "+addr.Ref(to)+" for its temp")
}
