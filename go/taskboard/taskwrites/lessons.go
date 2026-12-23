package taskwrites

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// lessonMost is the most bytes one lesson takes, so no one lesson fills the cap.
const lessonMost = 500

// RegisterLessons serves what agents learned: an agent adds and merges its own and the founder's (about: founder), anyone reads them, the
// owner removes one.
func RegisterLessons(s *rpc.Server) {
	s.Register("lesson.add", rpc.Method{Handler: lessonAdd})
	s.Register("lesson.merge", rpc.Method{Handler: lessonMerge})
	s.Register("lessons.list", rpc.Method{Handler: lessonsList, Read: true})
	s.Register("lesson.remove", rpc.Method{Handler: lessonRemove})
}

func lessonText(p map[string]any) (string, error) {
	s, err := text(p, "text")
	if err != nil {
		return "", err
	}
	s = strings.TrimSpace(s)
	if len(s) > lessonMost || textsafe.HasUnsafe(s) {
		return "", rpc.BadParam(fmt.Sprintf("text is one line of plain text, at most %d bytes", lessonMost), "text")
	}
	return s, nil
}

// fullRefusal is the add or merge past the cap, saying how to make room.
func fullRefusal(founder bool) error {
	whose, limit, merge, list := "your lessons are", lessons.LessonsCap, `hl lesson merge <ids> "<text>"`, "hl lesson list"
	if founder {
		whose, limit = "the owner's preferences are", lessons.PersonCap
		merge, list = `hl lesson merge <ids> "<text>" --about founder --said <comment|msg>`, "hl lesson list founder"
	}
	return refusal(fmt.Sprintf("%s at their %d-byte limit: merge similar ones with `%s` (`%s` shows their ids), then add this one",
		whose, limit, merge, list))
}

// aboutFounder is whether a lesson write is about the caller's founder (about: founder) rather than its own.
func aboutFounder(p map[string]any) (bool, error) {
	switch about, _ := p["about"].(string); about {
	case "":
		return false, nil
	case "founder":
		return true, nil
	default:
		return false, rpc.BadParam("about is founder, or left out for your own lesson", "about")
	}
}

// whose is the key a lesson write is kept under: the caller's, or its owner's for one about the founder.
func whose(tx *sql.Tx, me string, founder bool) (string, error) {
	if !founder {
		return paths.LearnsAs(tx, me) // a temp's lessons are the agent's it was hired from; a person's seat's its own
	}
	return addr.OwnerOf(tx, me)
}

// cited returns the reference to the founder's words: one of their comments or messages.
// Without said, or with one the founder did not write, a lesson about them is refused: who said it must be kept.
func cited(tx *sql.Tx, p map[string]any, me, founder string) (string, error) {
	v, ok := p["said"]
	if !ok || v == nil {
		return "", rpc.BadParam("said names the owner's own words this comes from: a comment number or a msg_<hash>", "said")
	}
	if n, ok := rpc.AsInt(v); ok {
		m, err := db.GetComment(tx, n)
		if err != nil {
			return "", err
		}
		if m == nil || m.Author != founder {
			return "", refusal(fmt.Sprintf("comment %d is not the owner's: cite a comment or message the owner wrote", n))
		}
		return fmt.Sprintf("comment %d", n), nil
	}
	rid, err := requestref.Resolve(tx, v, me, "said")
	if err != nil {
		return "", err
	}
	var requester string
	if err := tx.QueryRow("SELECT requester FROM requests WHERE id = ?", rid).Scan(&requester); err != nil {
		return "", err
	}
	if requester != founder {
		return "", refusal(fmt.Sprintf("%v is not the owner's: cite a comment or message the owner wrote", v))
	}
	return db.MsgName(tx, rid), nil
}

func lessonAdd(c *rpc.Conn, p map[string]any) (any, error) {
	s, err := lessonText(p)
	if err != nil {
		return nil, err
	}
	me := c.Caller.Actor()
	founder, err := aboutFounder(p)
	if err != nil {
		return nil, err
	}
	var tid int64
	if v, given := p["task"]; given && v != nil || !founder {
		if tid, err = taskID(p); err != nil {
			return nil, err
		}
		if tid <= 0 {
			return nil, rpc.BadParam("task is a task number", "task")
		}
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		agent, err := whose(tx, me, founder)
		if err != nil {
			return nil, err
		}
		if tid != 0 {
			if err := lessonTaskIsMine(tx, tid, me); err != nil {
				return nil, err
			}
		}
		var said string
		if founder {
			if said, err = cited(tx, p, me, agent); err != nil {
				return nil, err
			}
		}
		id, err := lessons.AddCitedLesson(tx, agent, s, tid, me, said)
		if errors.Is(err, lessons.ErrLessonsFull) {
			return nil, fullRefusal(founder)
		}
		if err != nil {
			return nil, err
		}
		next := "your next session starts with it"
		if founder {
			next = "added to the owner's preferences"
		}
		return accepted(fmt.Sprintf("Lesson %d kept: %s", id, next), map[string]any{"id": id}), nil
	})
}

// lessonTaskIsMine refuses a lesson on task tid unless me owns or holds it, itself or through a temp of its own, an idle one included.
func lessonTaskIsMine(tx *sql.Tx, tid int64, me string) error {
	t, err := getTask(tx, tid)
	if err != nil {
		return err
	}
	if t == nil {
		return refusal(fmt.Sprintf("no task T%d", tid))
	}
	for _, k := range []string{t.Owner, t.Acting} {
		if k == me {
			return nil
		}
		if from, err := paths.HiredFrom(tx, k); err != nil || from == me && from != "" {
			return err
		}
	}
	return refusal(fmt.Sprintf("T%d is not your task: keep a lesson on a task you or your temp work", tid))
}

func lessonMerge(c *rpc.Conn, p map[string]any) (any, error) {
	s, err := lessonText(p)
	if err != nil {
		return nil, err
	}
	raw, _ := p["ids"].([]any)
	var ids []int64
	for _, v := range raw {
		n, ok := rpc.AsInt(v)
		if !ok {
			return nil, rpc.BadParam("ids are lesson numbers", "ids")
		}
		if !slices.Contains(ids, n) {
			ids = append(ids, n)
		}
	}
	if len(ids) < 2 {
		return nil, rpc.BadParam("ids are two or more different lessons (yours, or the owner's with about)", "ids")
	}
	me := c.Caller.Actor()
	founder, err := aboutFounder(p)
	if err != nil {
		return nil, err
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		agent, err := whose(tx, me, founder)
		if err != nil {
			return nil, err
		}
		var said string
		if founder {
			if said, err = cited(tx, p, me, agent); err != nil {
				return nil, err
			}
		}
		id, err := lessons.MergeLessons(tx, agent, ids, s, me, said)
		var notLive lessons.NotLiveLesson
		switch {
		case errors.Is(err, lessons.ErrLessonsFull):
			return nil, fullRefusal(founder)
		case errors.As(err, &notLive):
			return nil, refusal(err.Error())
		case err != nil:
			return nil, err
		}
		return accepted(fmt.Sprintf("Lessons %s merged into lesson %d", joinIDs(ids), id), map[string]any{"id": id}), nil
	})
}

func lessonsList(c *rpc.Conn, p map[string]any) (any, error) {
	agent, _ := p["agent"].(string)
	if agent == "" {
		if c.Caller.Role != "agent" {
			return nil, rpc.BadParam("agent names whose lessons", "agent")
		}
		agent = c.Caller.Actor()
	}
	ownerRules, _ := p["owner_rules"].(bool)
	agent, live, err := readLessonList(c.Server().DB, agent, ownerRules)
	if err != nil {
		return nil, err
	}
	items := make([]any, 0, len(live))
	for _, l := range live {
		it := map[string]any{"id": l.ID, "agent": l.Agent, "text": l.Text, "count": 1, "created_by": l.CreatedBy,
			"created_at": time.Unix(l.CreatedAt, 0).UTC().Format(time.RFC3339)}
		if l.Task != 0 {
			it["task"] = l.Task
		}
		if actor.IsPerson(agent) {
			ruleView(it, rulesfold.FromLesson(l))
		}
		items = append(items, it)
	}
	limit := lessons.LessonsCap
	if actor.IsPerson(agent) {
		limit = lessons.PersonCap
	}
	return map[string]any{"agent": agent, "items": items, "bytes": len(lessons.Section(agent, live)), "cap": limit}, nil
}

// readLessonList returns the lesson holder and the rows to show. For an owner rule review, scope follows the agent a temp learned from.
func readLessonList(q *sql.DB, agent string, ownerRules bool) (string, []lessons.Lesson, error) {
	learns, err := paths.LearnsAs(q, agent)
	if err != nil {
		return "", nil, err
	}
	if !ownerRules {
		live, err := lessons.LiveLessons(q, learns)
		return learns, live, err
	}
	if actor.KindOf(agent) != actor.Agent {
		return "", nil, rpc.BadParam("name an agent to review its owner's rules", "agent")
	}
	owner, err := addr.OwnerOf(q, agent)
	if err != nil {
		return "", nil, err
	}
	live, err := lessons.RulesForLaunch(q, owner, learns)
	return owner, live, err
}

// ruleView puts a person's rule into its lesson's row: the rule alone as text, how often it was said, and the one quote kept,
// with the comment or chat message it was said in.
func ruleView(it map[string]any, r rulesfold.Rule) {
	it["text"], it["count"] = r.Text, r.Count
	if r.QuoteRef == "" {
		return
	}
	q := map[string]any{"text": r.Quote}
	if r.Task != 0 {
		q["task"] = r.Task
	}
	if n, ok := strings.CutPrefix(r.QuoteRef, "comment "); ok {
		if id, err := strconv.ParseInt(n, 10, 64); err == nil {
			q["comment"] = id
		}
	} else if strings.HasPrefix(r.QuoteRef, db.MsgPrefix) {
		q["message"] = r.QuoteRef
	}
	it["quote"] = q
}

func lessonRemove(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := rpc.AsInt(p["id"])
	if !ok {
		return nil, rpc.BadParam("id is a lesson number", "id")
	}
	me := c.Caller.Actor()
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if gone, err := lessons.RemoveLesson(tx, id, me); err != nil {
			return nil, err
		} else if !gone {
			e := rpc.NotFoundError(fmt.Sprintf("no lesson %d", id))
			e.Data = map[string]any{"what": "lesson"}
			return nil, e
		}
		return accepted(fmt.Sprintf("Lesson %d removed", id), nil), nil
	})
}

func joinIDs(ids []int64) string {
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = fmt.Sprint(id)
	}
	return strings.Join(s, ", ")
}
