package db

import (
	"encoding/json"
	"strconv"

	"github.com/handline/handline/go/kit/actor"
)

// SeenFloorMeta holds the comment number at or below which a task with no marker of its own counts as read.
const SeenFloorMeta = "task_seen_floor"

// ResultSeenFloorMeta holds the time at or before which a request that ended counts as seen.
const ResultSeenFloorMeta = "result_seen_floor"

// ResultSeenPrefixOf is the cursors holding when person last saw a task that had ended; a task ended after that is unseen again.
func ResultSeenPrefixOf(person string) string { return "result_seen:" + person + ":" }

func ResultSeenKey(person string, tid int64) string {
	return ResultSeenPrefixOf(person) + strconv.FormatInt(tid, 10)
}

// SeenPrefix is the cursors holding how far the owner has read each task's comments; SeenPrefixOf another person's.
const SeenPrefix = "task_seen:" + actor.OwnerKey + ":"

func SeenPrefixOf(person string) string { return "task_seen:" + person + ":" }

// SeenKey is how far person has read task tid's comments.
func SeenKey(person string, tid int64) string {
	return SeenPrefixOf(person) + strconv.FormatInt(tid, 10)
}

// LoginNeedPrefix is the meta rows holding a LoginNeed for each account that wants a login or stands stalled.
const LoginNeedPrefix = "founder_login_need:"

// LoginNeed is since when an account has wanted a login, and Unusable, when its stall is not a login's, the word for why it cannot be used.
type LoginNeed struct {
	Since    int64  `json:"since"`
	Unusable string `json:"unusable,omitempty"`
}

// ReadLoginNeed is the need a meta value holds; ok is false for a value that is not one.
func ReadLoginNeed(value string) (n LoginNeed, ok bool) {
	return n, json.Unmarshal([]byte(value), &n) == nil && n.Since > 0
}

// SetLoginNeed keeps need for acct, writing only when it changed.
func SetLoginNeed(q Q, acct string, need LoginNeed) error {
	raw, err := json.Marshal(need)
	if err != nil {
		return err
	}
	if v, _, err := Meta(q, LoginNeedPrefix+acct); err != nil || v == string(raw) {
		return err
	}
	return SetMeta(q, LoginNeedPrefix+acct, string(raw))
}

// DismissedPrefix keys the founder's dismissal of a warning (warning_dismissed:<its id>): it hides that warning while its since is the one kept.
const DismissedPrefix = "warning_dismissed:"

// WarningAnswerKind is the event that keeps the founder's answer to a warning on their turn for Requests' Decided: answer is dismissed,
// or for a step-down offer yes or not_now, beside what the warning was (reads.Env.WarningAbout).
const WarningAnswerKind = "warning_answer"

// ReviewOfferPrefix starts a step-down offer's warning id: review:<agent>:<work>.
const ReviewOfferPrefix = "review:"

// Answers to a warning.
const (
	AnswerDismissed = "dismissed"
	AnswerYes       = "yes"
	AnswerNotNow    = "not_now"
)

// AddWarningAnswer records by's answer to the warning about describes (nil: nothing is recorded).
func AddWarningAnswer(q Q, by, answer string, about map[string]any) error {
	if about == nil {
		return nil
	}
	_, err := AddEvent(q, by, WarningAnswerKind, KV{"warning", about["id"]}, KV{"title", about["title"]}, KV{"answer", answer},
		KV{"review", about["review"]})
	return err
}

// A founder warning kept in meta until its state says it is over. Each is one JSON Undelivered, by the request or the task it is about.
const (
	LostMessagePrefix = "founder_message_lost:"
	RefusedTaskPrefix = "founder_task_refused:"
)

// Undelivered is what did not reach whom, for a warning on the founder's turn.
type Undelivered struct {
	Agent string `json:"agent"`
	Why   string `json:"why"`
	At    int64  `json:"at"`
}

// NoteUndelivered records one warning under its prefix and id.
func NoteUndelivered(q Q, prefix string, id, at int64, agent, why string) error {
	raw, err := json.Marshal(Undelivered{Agent: agent, Why: why, At: at})
	if err != nil {
		return err
	}
	return SetMeta(q, prefix+strconv.FormatInt(id, 10), string(raw))
}
