package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// reasonMax is the longest cost reason kept: one line beside the task's spend.
const reasonMax = 200

// reasonMethod is task.reason: the holder's one line on why the task costs far above its usual, kept on the task; empty clears it.
func reasonMethod(c *rpc.Conn, p map[string]any) (any, error) {
	tid, err := taskID(p)
	if err != nil {
		return nil, err
	}
	reason, ok := p["reason"].(string)
	if !ok {
		return nil, badParam("reason is text (empty clears it)", "reason")
	}
	if strings.ContainsAny(reason, "\r\n") {
		return nil, badParam("reason is one line", "reason")
	}
	reason = strings.TrimSpace(textsafe.Oneline(reason))
	if utf8.RuneCountInString(reason) > reasonMax {
		return nil, badParam(fmt.Sprintf("reason is at most %d characters", reasonMax), "reason")
	}
	me := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		t, err := getTask(tx, tid)
		if err != nil || t == nil {
			return nil, refusalOr(fmt.Sprintf("no task T%d", tid), err)
		}
		if t.Acting != me && t.Owner != me {
			return nil, refusal(fmt.Sprintf("T%d is %s's: its holder says why it costs what it does", tid, addr.Ref(t.Acting)))
		}
		if _, err := tx.Exec("UPDATE tasks SET cost_reason = NULLIF(?, '') WHERE id = ?", reason, tid); err != nil {
			return nil, err
		}
		if err := addEvent(tx, me, "task_cost_reason", kv{"task_id", tid}, kv{"reason", reason}); err != nil {
			return nil, err
		}
		if reason == "" {
			return accepted(fmt.Sprintf("T%d's cost reason cleared", tid), nil), nil
		}
		return accepted(fmt.Sprintf("T%d's cost reason kept: %s", tid, reason), nil), nil
	})
}

// refusalOr is err when there is one, else the refusal msg.
func refusalOr(msg string, err error) error {
	if err != nil {
		return err
	}
	return refusal(msg)
}
