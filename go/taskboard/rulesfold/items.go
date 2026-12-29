package rulesfold

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// Item is one thing the person wrote, as the model reads it: what was said, the agent text it answered, on a task the task's title, and
// the agents whose work it may be about.
type Item struct {
	Ref  string `json:"ref"`
	Task string `json:"task,omitempty"`
	// Agents are, on a task, the agents that held it up to when it was said, the last the one holding it then; in chat, the agent it was
	// said to. Each is the agent whose lessons it keeps (a temp's are the agent's it was hired from; a person's seat keeps its own).
	Agents   []string `json:"agents,omitempty"`
	Answered string   `json:"answered,omitempty"`
	Said     string   `json:"said"`

	source string
	row    int64
	at     int64
	task   int64
	target string // a chat message's target as stored
}

// The two sources a person's words come from, each with a cursor of its own.
const (
	sourceComments = "comments"
	sourceCanon    = "canon"
	sourceChat     = "chat"
	sourceTried    = "tried" // not a source: when a fold last failed
)

const (
	minSaid      = 8    // shorter than this is an ack ("OK", "sure"), never a rule
	maxSaid      = 1200 // the most of one item the model reads
	maxChat      = 1500 // a longer chat message is pasted text, not the person's words
	maxAnswered  = 250
	rowsPerQuery = 400
)

var (
	marksBlock = regexp.MustCompile("(?s)```marks\\s*(\\[.*?\\])\\s*```")
	picture    = regexp.MustCompile(`!\[[^\]]*\]\(attachment:[^)]*\)`)
)

// clean is text as the model reads it: a picture's marks become the words written on them, an attached picture a placeholder.
func clean(s string) string {
	s = marksBlock.ReplaceAllStringFunc(s, func(m string) string {
		var marks []struct {
			Text string `json:"text"`
		}
		if json.Unmarshal([]byte(marksBlock.FindStringSubmatch(m)[1]), &marks) != nil {
			return ""
		}
		var out []string
		for _, k := range marks {
			out = append(out, "[mark: "+k.Text+"]")
		}
		return strings.Join(out, " ")
	})
	return strings.TrimSpace(picture.ReplaceAllString(s, "[picture]"))
}

func cut(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}

// Cursors are the last row of each source the fold has read.
type Cursors struct{ Comments, Chat int64 }

func cursorName(person, source string) string { return "rules_fold:" + person + ":" + source }

// ReadCursors are person's cursors, zero for a source never read.
func ReadCursors(q db.Q, person string) (Cursors, error) {
	var c Cursors
	for src, p := range map[string]*int64{sourceComments: &c.Comments, sourceChat: &c.Chat} {
		err := q.QueryRow("SELECT row_id FROM cursors WHERE name = ?", cursorName(person, src)).Scan(p)
		if err != nil && err != sql.ErrNoRows {
			return c, err
		}
	}
	return c, nil
}

func writeCursors(q db.Q, person string, c Cursors) error {
	for src, row := range map[string]int64{sourceComments: c.Comments, sourceChat: c.Chat} {
		if err := db.SetCursor(q, cursorName(person, src), row); err != nil {
			return err
		}
	}
	return nil
}

// Batch is what one step reads: the items to send, in the order they were said, and the cursors once they are folded in (rows too short
// to send move the cursor too).
type Batch struct {
	Items []Item
	Next  Cursors
	// Full is whether more was there to read than this batch took.
	Full bool
}

// ReadBatch is person's words after c, oldest first, up to budget bytes of items.
func ReadBatch(q db.Q, person string, c Cursors, budget int) (Batch, error) {
	comments, err := readComments(q, person, c.Comments)
	if err != nil {
		return Batch{}, err
	}
	chat, err := readChat(q, person, c.Chat)
	if err != nil {
		return Batch{}, err
	}
	fullComments, fullChat := len(comments) == rowsPerQuery, len(chat) == rowsPerQuery
	// Each source is in row order, so its cursor only moves forward; the two are merged by the time said, the one whose next row was said
	// first going next. A source that filled its query may have rows said before the other's next one: once it runs out, stop.
	b := Batch{Next: c}
	size := 0
	for len(comments)+len(chat) > 0 {
		var it Item
		switch {
		case len(comments) == 0 && fullComments, len(chat) == 0 && fullChat:
			b.Full = true
			return b, nil
		case len(chat) == 0 || len(comments) > 0 && comments[0].at <= chat[0].at:
			it, comments = comments[0], comments[1:]
		default:
			it, chat = chat[0], chat[1:]
		}
		if len(it.Said) >= minSaid {
			n := len(it.Said) + len(it.Answered) + len(it.Task) + 40
			if len(b.Items) > 0 && size+n > budget {
				b.Full = true
				return b, nil
			}
			size += n
			b.Items = append(b.Items, it)
		}
		if it.source == sourceComments {
			b.Next.Comments = it.row
		} else {
			b.Next.Chat = it.row
		}
	}
	b.Full = fullComments || fullChat
	return b, nil
}

// withAgents fills each item's Agents with those person owns: a person's words teach their own agents and their own seats of others',
// on their own account.
func withAgents(q db.Q, person string, items []Item) error {
	for i := range items {
		agents, err := agentsOf(q, items[i])
		if err != nil {
			return err
		}
		items[i].Agents = nil
		for _, a := range agents {
			owner, err := addr.OwnerOf(q, a)
			if err != nil {
				return err
			}
			if owner == person {
				items[i].Agents = append(items[i].Agents, a)
			}
		}
	}
	return nil
}

// agentsOf are the agents whose work it may be about (Item.Agents), each by the key its lessons are kept under, the last holder last.
func agentsOf(q db.Q, it Item) ([]string, error) {
	var who []string
	if it.task != 0 {
		var err error
		// who held it: its first owner, each agent it was handed to or that began it, each owner an edit set
		who, err = db.Collect[string](q.Query(`SELECT CASE WHEN kind IN ('task_new', 'task_request') THEN json_extract(payload, '$.owner')
			WHEN kind = 'task_handoff' THEN json_extract(payload, '$.to') WHEN kind = 'task_begin' THEN agent ELSE json_extract(payload, '$.owner.new') END
			FROM events WHERE kind IN ('task_new', 'task_request', 'task_handoff', 'task_begin', 'edit_task')
			AND CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END = ? AND ts <= ? ORDER BY ts, id`, it.task, it.at))(
			func(rows *sql.Rows) (k string, err error) {
				var v sql.NullString
				err = rows.Scan(&v)
				return v.String, err
			})
		if err != nil {
			return nil, err
		}
		if len(who) == 0 { // a task older than its events: its assignee now
			var owner string
			if err := q.QueryRow("SELECT owner FROM tasks WHERE id = ?", it.task).Scan(&owner); err != nil && err != sql.ErrNoRows {
				return nil, err
			}
			who = []string{owner}
		}
	} else if it.target != "" {
		who = []string{it.target}
	}
	var out []string
	for _, w := range who {
		if w == "" || actor.IsPerson(w) {
			continue
		}
		if actor.KindOf(w) != actor.Agent {
			k, err := paths.AgentKeyIn(q, w) // a chat target kept by name
			if err != nil {
				return nil, err
			}
			if k == "" {
				continue
			}
			w = k
		}
		k, err := paths.LearnsAs(q, w)
		if err != nil {
			return nil, err
		}
		out = slices.DeleteFunc(out, func(s string) bool { return s == k })
		out = append(out, k)
	}
	return out, nil
}

// readComments are person's task comments after row, each with the agent comment it answered: the one it replies to, or else the newest
// one before it on the task.
func readComments(q db.Q, person string, after int64) ([]Item, error) {
	return db.Collect[Item](q.Query(`SELECT m.id, CAST(m.created_at AS INTEGER), m.task_id, t.title, m.body,
		COALESCE((SELECT a.body FROM task_comments a WHERE a.task_id = m.task_id AND a.id < m.id AND a.author != m.author
			AND (m.reply_to IS NULL OR a.id = m.reply_to) ORDER BY a.id DESC LIMIT 1), '')
		FROM task_comments m JOIN tasks t ON t.id = m.task_id WHERE m.author = ? AND m.id > ? ORDER BY m.id LIMIT ?`, person, after, rowsPerQuery))(
		func(rows *sql.Rows) (it Item, err error) {
			var title, body, answered string
			err = rows.Scan(&it.row, &it.at, &it.task, &title, &body, &answered)
			it.source, it.Ref = sourceComments, fmt.Sprintf("comment %d", it.row)
			it.Task, it.Said, it.Answered = cut(title, 100), cut(clean(body), maxSaid), cut(clean(answered), maxAnswered)
			return it, err
		})
}

// chatSQL looks up the newest answer once per message, so that lookup must seek one pair of people (requests_requester_target), never walk
// all a target ever sent: it takes the newest of each table of requests (the board's and each store's) and not of the view over them,
// which reads every row.
func chatSQL(tables []sqltext.SQL) sqltext.SQL {
	var newest []sqltext.SQL
	for _, t := range tables {
		newest = append(newest, "SELECT * FROM (SELECT a.id, a.body FROM "+t+
			" a WHERE a.requester = r.target AND a.target = r.requester AND a.id < r.id ORDER BY a.id DESC LIMIT 1)")
	}
	return "SELECT r.id, r.ts, COALESCE(r.ref, ''), r.target, r.body,\n" +
		"\tCOALESCE((SELECT p.body FROM requests p WHERE p.id = r.parent_id),\n" +
		"\t\t(SELECT body FROM (" + sqltext.Join(newest, " UNION ALL ") + ") ORDER BY id DESC LIMIT 1), '')\n" +
		"\tFROM requests r WHERE r.requester = ? AND r.kind = 'say' AND r.id > ? ORDER BY r.id LIMIT ?"
}

// readChat are the chat messages person typed after row, each with the message it answered: its parent, or else the newest one its
// target sent the person before it. A message longer than maxChat is pasted, and read as nothing.
func readChat(q db.Q, person string, after int64) ([]Item, error) {
	tables, err := store.RequestTables(q)
	if err != nil {
		return nil, err
	}
	return db.Collect[Item](q.Query(string(chatSQL(tables)), person, after, rowsPerQuery))(
		func(rows *sql.Rows) (it Item, err error) {
			var ref, body, answered string
			err = rows.Scan(&it.row, &it.at, &ref, &it.target, &body, &answered)
			it.source, it.Ref = sourceChat, db.MsgPrefix+ref
			if body = clean(body); len(body) <= maxChat {
				it.Said = cut(body, maxSaid)
			}
			it.Answered = cut(clean(answered), maxAnswered)
			return it, err
		})
}
