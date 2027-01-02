package reads

import (
	"encoding/json"
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/handline/handline/go/agentctl/verdict"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/sysres"
)

// founderWarning is what the daemon needs of the founder and cannot do itself, read from state, so it leaves when the state does.
type founderWarning struct {
	id, title string
	since     any
	task      int64  // the task it is about; 0 for none
	worse     string // login: why the account cannot be used, so a warning grown worse is not hidden by its dismissal
	view      map[string]any
}

// founderWarnings is PendingWarning's rows, less those the founder dismissed (warning.dismiss).
func (e *Env) founderWarnings() ([]founderWarning, error) {
	if e.once != nil && e.once.warned {
		return slices.Clone(e.once.warnings), nil
	}
	all, err := e.allFounderWarnings()
	if err != nil {
		return nil, err
	}
	dismissed, err := e.dismissed()
	if err != nil {
		return nil, err
	}
	out := slices.DeleteFunc(all, func(w founderWarning) bool { return hidden(dismissed, w) })
	if e.once != nil {
		e.once.warnings, e.once.warned = slices.Clone(out), true
	}
	return out, nil
}

// hidden is whether the founder's dismissal of w, kept in dismissed by id, hides it now.
func hidden(dismissed map[string]string, w founderWarning) bool {
	kept, ok := dismissed[w.id]
	return ok && kept == sinceKey(w)
}

// dismissed is the since of each dismissed warning, by its id.
func (e *Env) dismissed() (map[string]string, error) {
	rows, err := query(e.DB, "SELECT name, value FROM meta WHERE name LIKE ? ESCAPE '\\'", sqltext.LikePrefix(db.DismissedPrefix))
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, r := range rows {
		out[strings.TrimPrefix(r.str("name"), db.DismissedPrefix)] = r.str("value")
	}
	return out, nil
}

// sinceKey is what a dismissal keeps of the warning it hides: its since, and how bad it is.
func sinceKey(w founderWarning) string {
	return fmt.Sprint(w.since, " ", w.worse)
}

// WarningSinces is the since of each warning the founder has now, dismissed or not, as a dismissal keeps it, by id.
func (e *Env) WarningSinces() (map[string]string, error) {
	all, err := e.allFounderWarnings()
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(all))
	for _, w := range all {
		out[w.id] = sinceKey(w)
	}
	return out, nil
}

// allFounderWarnings is every warning the state holds now for the person the reads are for: the machine's are an owner's, and anyone
// else has only their own GitHub ones.
func (e *Env) allFounderWarnings() ([]founderWarning, error) {
	owner, err := e.personIsOwner()
	if err != nil {
		return nil, err
	}
	if !owner {
		return e.gitHubWarnings()
	}
	var out []founderWarning
	for _, n := range e.machineNeeds() {
		need := n.(map[string]any)
		kind := need["kind"].(string)
		view := map[string]any{"kind": kind}
		if id := joined.NodeIDOf(e.Home); id != "" {
			view["machine"] = id
		}
		if slow, ok := need["slow"]; ok {
			view["slow"] = slow
		}
		out = append(out, founderWarning{id: kind, title: need["text"].(string), since: need["since"], view: view})
	}
	logins, err := e.loginWarnings()
	if err != nil {
		return nil, err
	}
	out = append(out, logins...)
	gitHub, err := e.gitHubWarnings()
	if err != nil {
		return nil, err
	}
	out = append(out, gitHub...)
	out = append(out, e.signInWarnings()...)
	lost, err := e.lostMessages()
	if err != nil {
		return nil, err
	}
	refused, err := e.refusedTasks()
	if err != nil {
		return nil, err
	}
	notices, err := e.founderNotices()
	if err != nil {
		return nil, err
	}
	return append(append(append(out, lost...), refused...), notices...), nil
}

// gitHubWarnings exposes only the viewer's own refused connections.
func (e *Env) gitHubWarnings() ([]founderWarning, error) {
	rows, err := githubconn.List(e.DB)
	if err != nil {
		return nil, err
	}
	var out []founderWarning
	for _, row := range rows {
		if row.Person != e.person() || row.State != githubconn.Refused {
			continue
		}
		name, err := db.NodeName(e.DB, row.Node, sysres.MachineName())
		if err != nil {
			return nil, err
		}
		if name == "" {
			name = row.Node
		}
		out = append(out, founderWarning{id: "github:" + row.Person + "@" + row.Node, title: "GitHub sign-in ended on " + name,
			since: ts(row.Since), view: map[string]any{"kind": "github", "machine": row.Node, "machine_name": name, "login": row.Login, "reason": "ended"}})
	}
	return out, nil
}

// WarningAbout is what the founder answers when they answer warning id now, for the record of it (db.WarningAnswerKind): its title; nil
// when no such warning is on their turn, dismissed ones left out.
func (e *Env) WarningAbout(id string) (map[string]any, error) {
	on, err := e.founderWarnings()
	if err != nil {
		return nil, err
	}
	for _, w := range on {
		if w.id == id {
			return w.about(), nil
		}
	}
	return nil, nil
}

// about is a warning as its answer's record keeps it.
func (w founderWarning) about() map[string]any {
	return map[string]any{"id": w.id, "title": w.title}
}

// keepAccountStallRooms keeps capacity details for an unusable account when the viewer owns a stalled agent on it.
func (e *Env) keepAccountStallRooms(rooms map[string]db.NoRoom, needs map[string]db.LoginNeed) error {
	hasStallRoom := false
	for account, room := range rooms {
		if room.Kind != "login" {
			continue
		}
		if _, unusable := needs[account]; !unusable {
			delete(rooms, account)
			continue
		}
		hasStallRoom = true
	}
	if !hasStallRoom {
		return nil
	}
	stalls, err := query(e.DB, `SELECT DISTINCT s.account FROM agent_state s JOIN agents a ON s.agent = 'a' || a.id
		JOIN accounts kept ON kept.name = s.account AND kept.owner = a.owner
		WHERE a.owner = ? AND a.enabled = 1 AND s.state = 'STALLED' AND s.stop_kind = ?`, e.person(), string(verdict.StuckLogin))
	if err != nil {
		return err
	}
	stalled := map[string]bool{}
	for _, stall := range stalls {
		stalled[stall.str("account")] = true
	}
	for account, room := range rooms {
		if room.Kind == "login" && !stalled[account] {
			delete(rooms, account)
		}
	}
	return nil
}

// loginWarnings reads account stalls and usage warnings. Missing logins surface through the agents waiting for them.
func (e *Env) loginWarnings() ([]founderWarning, error) {
	rows, err := query(e.DB, "SELECT name, value FROM meta WHERE name LIKE ? ESCAPE '\\' ORDER BY name", sqltext.LikePrefix(db.LoginNeedPrefix))
	if err != nil {
		return nil, err
	}
	rooms, err := db.NoRooms(e.DB)
	if err != nil {
		return nil, err
	}
	needs := map[string]db.LoginNeed{}
	for _, r := range rows {
		account := strings.TrimPrefix(r.str("name"), db.LoginNeedPrefix)
		if need, ok := db.ReadLoginNeed(r.str("value")); ok && need.Unusable != "" {
			needs[account] = need
		}
	}
	if err := e.keepAccountStallRooms(rooms, needs); err != nil {
		return nil, err
	}
	accts := make([]string, 0, len(needs)+len(rooms))
	for a := range needs {
		accts = append(accts, a)
	}
	for a := range rooms {
		if _, ok := needs[a]; !ok {
			accts = append(accts, a)
		}
	}
	sort.Strings(accts)
	out := make([]founderWarning, 0, len(accts))
	for _, a := range accts {
		need, hasNeed := needs[a]
		room, hasRoom := rooms[a]
		title, since, worse := accountTrouble(team.AccountName(e.DB, e.Home, a), need, hasNeed, room), need.Since, need.Unusable
		if !hasNeed {
			since = room.Since
		}
		if hasRoom {
			worse = strings.TrimSpace(worse + " noroom:" + room.Kind)
		}
		out = append(out, founderWarning{id: "login:" + a, title: title, since: ts(since), worse: worse, view: map[string]any{"kind": "login", "account": a}})
	}
	return out, nil
}

// accountTrouble is the line for an account's warning: what is wrong with it, and where its agents stand when no other account has room.
func accountTrouble(label string, need db.LoginNeed, hasNeed bool, room db.NoRoom) string {
	title := fmt.Sprintf("Account %s cannot be used.", label)
	switch {
	case hasNeed:
		title = fmt.Sprintf("Account %s cannot be used: %s.", label, need.Unusable)
	case room.Kind == "ended":
		title = fmt.Sprintf("Account %s's subscription has ended.", label)
	case room.Kind == "paused":
		title = fmt.Sprintf("Account %s is paused.", label)
	}
	switch room.Kind {
	case "":
		return title
	case "login":
		return fmt.Sprintf("%s Its agents are stopped: no other account has room (%s).", title, room.Room)
	}
	return fmt.Sprintf("%s Its agents stay on it: no other account has room (%s).", title, room.Room)
}

func (e *Env) undelivered(prefix string, each func(id int64, u db.Undelivered) error) error {
	names, err := query(e.DB, "SELECT name, value FROM meta WHERE name LIKE ? ESCAPE '\\' ORDER BY name", sqltext.LikePrefix(prefix))
	if err != nil {
		return err
	}
	for _, n := range names {
		var u db.Undelivered
		id, perr := strconv.ParseInt(strings.TrimPrefix(n.str("name"), prefix), 10, 64)
		if perr != nil || json.Unmarshal([]byte(n.str("value")), &u) != nil {
			continue
		}
		if err := each(id, u); err != nil {
			return err
		}
	}
	return nil
}

// lostMessages is each message of the founder's that was never seen to arrive: over once it is (or it is withdrawn), or once a later message
// of theirs to that agent is written and not lost too, or lost and since arrived, which is what the warning asks them to do.
func (e *Env) lostMessages() ([]founderWarning, error) {
	var out []founderWarning
	err := e.undelivered(db.LostMessagePrefix, func(id int64, u db.Undelivered) error {
		r, err := queryOne(e.DB, "SELECT r.ref, r.body FROM requests r WHERE r.id = ? AND "+db.NeverArrived("r.")+" "+
			"AND NOT EXISTS (SELECT 1 FROM requests n WHERE n.requester = r.requester AND n.target = r.target AND n.id > r.id AND n.typed_at IS NOT NULL "+
			"AND ("+db.Arrived("n.")+" OR NOT EXISTS (SELECT 1 FROM meta WHERE name = ? || n.id)))", id, db.LostMessagePrefix)
		if err != nil || r == nil {
			return err
		}
		ref := db.MsgPrefix + r.str("ref")
		out = append(out, founderWarning{id: "delivery:" + ref, since: ts(u.At), view: map[string]any{"kind": "delivery", "agent": u.Agent, "ref": ref},
			title: lostTitle(u.Agent, u.Why, textsafe.Cut(firstLine(r.str("body")), 80))})
		return nil
	})
	return out, err
}

// lostTitle is the warning for a lost message. A ! line that was written may have run, and sending it again runs it again, so its warning says
// to look first.
func lostTitle(agent, outcome, line string) string {
	if strings.HasPrefix(line, "!") && lostWord(outcome) != "was not read" {
		return fmt.Sprintf("Your command to %s may or may not have run: look at its terminal before running it again: %s", addr.Ref(agent), line)
	}
	return fmt.Sprintf("Your message to %s %s: %s", addr.Ref(agent), lostWord(outcome), line)
}

// lostWord is the delivery's outcome cut to what the founder can act on.
func lostWord(outcome string) string {
	if strings.HasPrefix(outcome, "was not written") {
		return "was not read"
	}
	return "may not have been read"
}

// refusedTasks is each task queued for an agent with no lead whose delivery was refused: over once it is delivered, given to another or ended.
func (e *Env) refusedTasks() ([]founderWarning, error) {
	var out []founderWarning
	err := e.undelivered(db.RefusedTaskPrefix, func(id int64, u db.Undelivered) error {
		t, err := queryOne(e.DB, "SELECT t.title FROM tasks t WHERE t.id = ? AND "+openTask+" AND "+db.ActingSQL("t")+" = ? AND NOT EXISTS "+
			"(SELECT 1 FROM task_requests l JOIN requests r ON r.id = l.request_id WHERE l.task_id = t.id AND r.target = ? AND r.kind = 'task' AND r.ts >= ?)", id, u.Agent, u.Agent, u.At)
		if err != nil || t == nil {
			return err
		}
		out = append(out, founderWarning{id: fmt.Sprintf("undelivered:%d", id), task: id, since: ts(u.At), view: map[string]any{"kind": "undelivered", "agent": u.Agent},
			title: fmt.Sprintf("T%d could not be delivered to %s: %s", id, addr.Ref(u.Agent), u.Why)})
		return nil
	})
	return out, err
}

// founderNotices is each notice the board kept for the founder (db.FounderNotice), until db.FounderNoticeOver.
func (e *Env) founderNotices() ([]founderWarning, error) {
	all, err := db.FounderNotices(e.DB)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(all))
	for name := range all {
		names = append(names, name)
	}
	sort.Strings(names)
	var out []founderWarning
	for _, name := range names {
		n := all[name]
		over, err := db.FounderNoticeOver(e.DB, n)
		if err != nil {
			return nil, err
		}
		if over {
			continue
		}
		out = append(out, founderWarning{id: strings.TrimPrefix(name, "founder_"), task: n.Task, since: ts(n.At),
			view: map[string]any{"kind": "notice", "agent": n.Agent}, title: n.Text})
	}
	return out, nil
}
