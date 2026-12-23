// Package requestref turns what a caller names a request by (its integer id, or its ref) into the id, for a viewer who may read it.
// It sits below reads and the write packages so every request-naming param goes through the same rule.
package requestref

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// MinPrefix is the shortest ref prefix taken; a ref is 12 hex characters.
const MinPrefix = 6

var refShape = regexp.MustCompile(`^[0-9a-f]{6,12}$`)

// Viewer is who reads as the caller: its own key, a device's its person's.
func Viewer(c *rpc.Conn) string {
	if c != nil {
		return c.Caller.Actor()
	}
	return actor.OwnerKey
}

// MayRead is whether viewer may read request id: its requester or target; a person, but for another person's chat with an agent; the
// assignee, owner or opener of a task linked to it; and the target of a message a person sent under it (a quote).
func MayRead(q db.Q, viewer string, id int64, requester, target string) bool {
	if viewer == requester || viewer == target {
		return true
	}
	if actor.IsPerson(viewer) {
		return !OthersChat(q, viewer, id)
	}
	var linked int
	if err := q.QueryRow(string("SELECT (SELECT COUNT(*) FROM task_requests l JOIN tasks t ON t.id = l.task_id WHERE l.request_id = ?1 AND "+
		"(t.owner = ?2 OR t.opened_by = ?2 OR t.reporter = ?2)) + (SELECT COUNT(*) FROM requests q WHERE q.parent_id = ?1 AND q.target = ?2 AND "+
		actor.PersonSQL("q.requester")+")"), id, viewer).Scan(&linked); err != nil {
		return false
	}
	return linked > 0
}

// OthersChatSQL is the SQL test that a row of requests is a say between a person and an agent, either way, whose person is not the
// viewer bound to its one ?: that person's chat, which only they read. MayRead and every chat view ask this one test.
var OthersChatSQL sqltext.SQL = "(kind = 'say' AND ? NOT IN (requester, target) AND ((" + actor.PersonSQL("requester") + " AND " +
	actor.AgentSQL("target") + ") OR (" + actor.PersonSQL("target") + " AND " + actor.AgentSQL("requester") + ")))"

// OthersChat is whether request id is another person's chat with an agent, for viewer (OthersChatSQL). A failed read counts as one.
func OthersChat(q db.Q, viewer string, id int64) bool {
	var other bool
	err := q.QueryRow(string("SELECT "+OthersChatSQL+" FROM requests WHERE id = ?"), viewer, id).Scan(&other)
	return err != nil || other
}

// SessionSeat is the seat of agent whose session (its chat, transcript, terminal and prompts) viewer watches and acts in: a person works
// with an agent through a seat of their own, made on first use (team.SeatFor), since a session holds its person's typed words and the
// agent's replies to them and runs on that person's accounts; the agent's owner works with the agent's own row. An agent acts for its
// owner (addr.OwnerOf), so it reaches the seat of that person; any other caller (the daemon's own) reaches agent itself.
func SessionSeat(q db.Q, viewer, agent string) (string, error) {
	person, err := sessionPerson(q, viewer)
	if err != nil || person == "" {
		return agent, err
	}
	return team.SeatFor(q, agent, person, time.Now().Unix())
}

// ViewSeat is SessionSeat for a read, which makes no seat: "" while viewer's person has no seat of agent yet.
func ViewSeat(q db.Q, viewer, agent string) (string, error) {
	person, err := sessionPerson(q, viewer)
	if err != nil || person == "" {
		return agent, err
	}
	_, seat, err := team.FindSeat(q, agent, person)
	return seat, err
}

// SessionRefusal is why viewer may not watch or act in the session of agent, which may be a seat, nil when it may: when agent is not the
// seat viewer works with (ViewSeat). Another person reaches the agent by tasks and comments.
func SessionRefusal(q db.Q, viewer, agent string) error {
	seat, err := ViewSeat(q, viewer, agent)
	if err != nil || seat == agent {
		return err
	}
	return rpc.Refused("this session (its chat, transcript and terminal) is another person's; reach the agent by a task or a comment", "owner", "")
}

// PromptPerson is the person whose turn a prompt of agent's is: the person whose seat agent is, its owner, the one viewer SessionRefusal
// lets answer it.
func PromptPerson(q db.Q, agent string) (string, error) { return addr.OwnerOf(q, agent) }

// sessionPerson is the person whose seat viewer works with: a person themself, an agent's owner; "" for any other caller.
func sessionPerson(q db.Q, viewer string) (string, error) {
	if k := actor.KindOf(viewer); k != actor.Person && k != actor.Agent {
		return "", nil
	}
	return addr.OwnerOf(q, viewer)
}

// Resolve is the id of the request value names in field: a JSON integer is an id; a string is msg_<hash> or the bare hash, a prefix of its
// ref of at least MinPrefix characters matched only among the requests viewer may read. A #<n> names a pull request and is refused. One
// viewer may not read is not_found, like one that does not exist.
func Resolve(q db.Q, value any, viewer, field string) (int64, error) {
	if id, ok := rpc.AsInt(value); ok {
		var requester, target string
		err := q.QueryRow("SELECT requester, target FROM requests WHERE id = ?", id).Scan(&requester, &target)
		if err != nil || !MayRead(q, viewer, id, requester, target) {
			n := strconv.FormatInt(id, 10)
			return 0, noRequest(n, n)
		}
		return id, nil
	}
	s, ok := value.(string)
	typed := strings.ToLower(strings.TrimSpace(s))
	if ok && strings.HasPrefix(typed, "#") {
		return 0, rpc.BadRequestError(PRRefusal(typed), field, rpc.InvalidParams)
	}
	ref := strings.TrimPrefix(typed, db.MsgPrefix)
	if !ok || !refShape.MatchString(ref) {
		return 0, rpc.BadRequestError(fmt.Sprintf("%s is a message: %s<hash>, or the hash alone (%d to 12 of its hex characters)", field, db.MsgPrefix, MinPrefix),
			field, rpc.InvalidParams)
	}
	rows, err := q.Query("SELECT id, requester, target FROM requests WHERE ref >= ? AND ref < ? ORDER BY id", ref, ref+"g")
	if err != nil {
		return 0, err
	}
	type cand struct {
		id                int64
		requester, target string
	}
	var all []cand
	for rows.Next() {
		var c cand
		if err := rows.Scan(&c.id, &c.requester, &c.target); err != nil {
			rows.Close()
			return 0, err
		}
		all = append(all, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return 0, err
	}
	var found []int64
	for _, c := range all {
		if MayRead(q, viewer, c.id, c.requester, c.target) {
			found = append(found, c.id)
		}
	}
	switch len(found) {
	case 0:
		return 0, noRequest(ref, db.MsgPrefix+ref)
	case 1:
		return found[0], nil
	}
	return 0, rpc.BadRequestError(fmt.Sprintf("%s%s is ambiguous: it begins %d messages you may read; give more of the hash", db.MsgPrefix, ref, len(found)),
		field, rpc.InvalidParams)
}

// PRRefusal is the one line a #<n> where a message is named gets: # names a pull request.
func PRRefusal(typed string) string {
	if n := strings.TrimPrefix(typed, "#"); n != "" && strings.Trim(n, "0123456789") == "" {
		return fmt.Sprintf("#%s is PR %s; a message is named %s<hash>", n, n, db.MsgPrefix)
	}
	return fmt.Sprintf("%s: a # names a pull request; a message is named %s<hash>", typed, db.MsgPrefix)
}

// Missing is the id or ref a caller gave that Resolve found no request of its for, so a method answers it as it answers a missing one.
func Missing(err error) (string, bool) {
	var e *rpc.Error
	if errors.As(err, &e) && e.Code == "not_found" && e.Data["what"] == "request" {
		name, _ := e.Data["name"].(string)
		return name, true
	}
	return "", false
}

func noRequest(name, shown string) *rpc.Error {
	err := rpc.NotFoundError("no request " + shown)
	err.Data = map[string]any{"what": "request", "name": name}
	return err
}
