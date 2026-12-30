package prompts

import (
	"fmt"

	"github.com/handline/handline/go/kit/store"
)

// Choice is what Answer hands a waiting question: Yes allows it, otherwise it is denied, with Note as the reason. Always also keeps
// the question's rule or its capture's app. Answer is a question's answer: the picked labels or the typed text. By is who answered.
type Choice struct {
	Yes, Always      bool
	Note, Answer, By string
	Who              string // the key of who answered
}

// Answer answers the question of block blockID with choice. Only the questions a call waits on are answered here (the hook's, or a Chat
// session's stream): they are the only prompt rows there are, and each is answered by returning the decision to that call. An answer
// that reaches no call writes nothing on the row.
func (e *Env) Answer(blockID int64, c Choice) (bool, string) {
	row, err := e.get(blockID)
	if err != nil {
		return false, err.Error()
	}
	if row == nil {
		return false, fmt.Sprintf("no prompt %d", blockID)
	}
	if row.GoneAt.Valid {
		return false, row.Agent + ": the prompt is gone - nothing sent"
	}
	if !row.Waits() {
		return false, row.Agent + ": this prompt was not asked through the hook - answer it in its terminal"
	}
	return e.answerHook(row, c)
}

// delivered records on row that c reached its call: answered_at, and how it ended (Allowed or Denied, a deny's reason as the note, and
// who answered), so the chat's prompt item says it and the view the call writes on closing ends the waits it stood for. It is written
// before the call is let go, and the call gets its answer even when the write fails: the answer is the call's.
func (e *Env) delivered(row *Block, c Choice, said string) (bool, string) {
	label, note := "Denied", c.Note
	if row.Kind == "question" {
		label, note = "Cancelled", ""
		if c.Yes {
			label, note = "Answered", c.Answer
		}
	} else if c.Always {
		label, note = "Allowed always", ""
	} else if c.Yes {
		label, note = "Allowed", ""
	}
	_, _ = store.ExecEach(e.DB, "UPDATE @store.prompt_blocks SET answered_at = ?, answer_ok = 1, "+
		"answer_label = ?, answer_note = ?, answer_by = ? WHERE id = ?", e.now().Unix(), label, note, c.By, row.ID)
	return true, said
}
