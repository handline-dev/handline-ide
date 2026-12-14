// Package addr turns the words an agent or a person types into keys, and keys back into the words a reader would use
// (docs/design/people-workspaces.md, Addresses and Mentions). It is the only place a who word becomes a key.
package addr

import (
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/handline/handline/go/kit/actor"
)

// Q is what the lookups read: a *sql.DB or a *sql.Tx.
type Q interface {
	QueryRow(query string, args ...any) *sql.Row
	Query(query string, args ...any) (*sql.Rows, error)
}

// Who is the one a word is resolved for, or a text written out for: its key and the workspace whose agent names it may use (0 for
// none, as for a person typing outside every project folder).
type Who struct {
	Key       string
	Workspace int64
	Task      int64 // the task the words are about: human on it is the task's person (TaskPerson); 0 for none
}

// Of is who key is: an agent's own workspace, or for a person the workspace whose project folder holds cwd (none when cwd is "" or
// in no workspace's folder).
func Of(q Q, key, cwd string) (Who, error) {
	w := Who{Key: key}
	switch k, id, _ := actor.Parse(key); k {
	case actor.Agent:
		err := q.QueryRow("SELECT workspace FROM agents WHERE id = ?", id).Scan(&w.Workspace)
		if errors.Is(err, sql.ErrNoRows) {
			err = nil
		}
		return w, err
	case actor.Person:
		if cwd == "" {
			return w, nil
		}
		rows, err := q.Query("SELECT id, folder FROM workspaces")
		if err != nil {
			return w, err
		}
		defer rows.Close()
		best := -1
		for rows.Next() {
			var id int64
			var folder string
			if err := rows.Scan(&id, &folder); err != nil {
				return w, err
			}
			// The deepest folder wins, so a project inside another resolves to its own workspace.
			if within(cwd, folder) && len(folder) > best {
				best, w.Workspace = len(folder), id
			}
		}
		return w, rows.Err()
	}
	return w, nil
}

func within(dir, folder string) bool {
	if folder == "" {
		return false
	}
	rel, err := filepath.Rel(evaluated(folder), evaluated(dir))
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// evaluated is p with its symlinks followed (/var is /private/var on macOS), or cleaned when it cannot be.
func evaluated(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// Refusal is a word that names no one the caller may reach: Msg lists the names it may use.
type Refusal struct{ Msg string }

func (r *Refusal) Error() string { return r.Msg }

// Resolve is the key word names for c, tried in this order: human (c's owner), a key that names a row, an agent of c's workspace,
// "workspace/agent", a workspace (its lead), an agent whose name no other agent has, a handle. Anything else is a *Refusal.
func Resolve(q Q, c Who, word string) (string, error) {
	if word == "human" {
		return ownerOf(q, c)
	}
	if k, id, ok := actor.Parse(word); ok {
		if there, err := exists(q, k, id); there || err != nil {
			return word, err
		}
	}
	try := []struct {
		query string
		args  []any
		kind  actor.Kind
	}{
		{"SELECT id FROM agents WHERE workspace = ? AND name = ?", []any{c.Workspace, word}, actor.Agent},
		{"SELECT a.id FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE w.name || '/' || a.name = ?", []any{word}, actor.Agent},
		{"SELECT lead FROM workspaces WHERE name = ? AND lead IS NOT NULL", []any{word}, actor.Agent},
		{"SELECT MIN(id) FROM agents WHERE name = ? HAVING COUNT(*) = 1", []any{word}, actor.Agent},
		{"SELECT id FROM people WHERE handle = ?", []any{word}, actor.Person},
	}
	for _, t := range try {
		var id int64
		err := q.QueryRow(t.query, t.args...).Scan(&id)
		if err == nil {
			return actor.Key(t.kind, id), nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	}
	return "", refusal(q, c, word)
}

// OwnerOf is the person who owns key: an agent's owner, a person themself, else the install's owner.
func OwnerOf(q Q, key string) (string, error) { return ownerOf(q, Who{Key: key}) }

// ownerOf is the person human names for c: on a task, its Decider; else an agent's owner, a person themselves, else the install's owner.
func ownerOf(q Q, c Who) (string, error) {
	if c.Task != 0 {
		return Decider(q, c.Task)
	}
	if k, id, _ := actor.Parse(c.Key); k == actor.Agent {
		var owner string
		err := q.QueryRow("SELECT owner FROM agents WHERE id = ?", id).Scan(&owner)
		if err == nil && owner != "" {
			return owner, nil
		}
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return "", err
		}
	} else if k == actor.Person {
		return c.Key, nil
	}
	return actor.Owner(q)
}

func exists(q Q, k actor.Kind, id int64) (bool, error) {
	table := map[actor.Kind]string{actor.Person: "people", actor.Workspace: "workspaces", actor.Agent: "agents", actor.Account: "accounts"}[k]
	switch {
	case k == actor.Reserved:
		return true, nil
	case k == actor.Device:
		var n int
		err := q.QueryRow("SELECT COUNT(*) FROM devices WHERE id = ?", actor.Key(k, id)).Scan(&n)
		return n > 0, err
	case table == "":
		return false, nil
	}
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM "+table+" WHERE id = ?", id).Scan(&n)
	return n > 0, err
}

// refusal says word names no one, and which words c may use instead.
func refusal(q Q, c Who, word string) error {
	var agents, workspaces, handles []string
	read := func(into *[]string, query string, args ...any) error {
		rows, err := q.Query(query, args...)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				return err
			}
			*into = append(*into, s)
		}
		return rows.Err()
	}
	if err := errors.Join(
		read(&agents, "SELECT name FROM agents WHERE workspace = ? ORDER BY name", c.Workspace),
		read(&workspaces, "SELECT name FROM workspaces WHERE id != ? ORDER BY name", c.Workspace),
		read(&handles, "SELECT handle FROM people WHERE handle IS NOT NULL AND handle != '' ORDER BY handle"),
	); err != nil {
		return err
	}
	parts := []string{"human"}
	if len(agents) > 0 {
		parts = append(parts, "an agent of your workspace ("+strings.Join(agents, ", ")+")")
	}
	if len(workspaces) > 0 {
		parts = append(parts, "a workspace, whose lead receives it ("+strings.Join(workspaces, ", ")+")")
	}
	if len(handles) > 0 {
		parts = append(parts, "a person ("+strings.Join(handles, ", ")+")")
	}
	return &Refusal{fmt.Sprintf("%q names no one you can reach: use %s", word, strings.Join(parts, ", or "))}
}

// Name is the word r would use for key: an agent by its name, as "workspace/name" when it is of another workspace than r's and another
// agent has its name; r's owner or r itself as a person as human, any other person by handle or display name. Each resolves back for r.
// A key that names no row is written as it is. A bare name resolves back because no agent may be named as a workspace (names.Check).
func Name(q Q, r Who, key string) string {
	k, id, ok := actor.Parse(key)
	if !ok {
		return key
	}
	var name string
	var err error
	switch k {
	case actor.Reserved:
		if key == actor.Sys {
			return "task-board"
		}
		return key
	case actor.Agent:
		var ws, same int64
		var wsName string
		err = q.QueryRow(`SELECT a.name, a.workspace, w.name, (SELECT COUNT(*) FROM agents b WHERE b.name = a.name)
			FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE a.id = ?`, id).Scan(&name, &ws, &wsName, &same)
		if err == nil && ws != r.Workspace && same > 1 {
			name = wsName + "/" + name
		}
	case actor.Person:
		if owner, _ := ownerOf(q, r); owner == key {
			return "human"
		}
		err = q.QueryRow("SELECT COALESCE(NULLIF(handle, ''), display_name) FROM people WHERE id = ?", id).Scan(&name)
	case actor.Workspace:
		err = q.QueryRow("SELECT name FROM workspaces WHERE id = ?", id).Scan(&name)
	case actor.Account:
		err = q.QueryRow("SELECT COALESCE(NULLIF(label, ''), name) FROM accounts WHERE id = ?", id).Scan(&name)
	case actor.Device:
		err = q.QueryRow("SELECT name FROM devices WHERE id = ?", key).Scan(&name)
	}
	if err != nil || name == "" {
		return key
	}
	return name
}

// Address is the word the reader whose key is reader can type for key: its Name when that resolves back to key, else the key itself (the
// daemon, a key with no row), which resolves too.
func Address(q Q, reader, key string) string {
	r, err := Of(q, reader, "")
	if err != nil {
		return key
	}
	if n := Name(q, r, key); n != key {
		if k, err := Resolve(q, r, n); err == nil && k == key {
			return n
		}
	}
	return key
}

// Ref is key as a token in text the daemon writes for more than one reader: each reader's copy writes it out as @ and its name
// (Render), and a rename changes no stored text. A command a reader types names the who with Address instead.
func Ref(key string) string {
	if _, _, ok := actor.Parse(key); !ok {
		return key // a word that is no key (a name, a phrase) stays as it is
	}
	return "<@" + key + ">"
}

// For is Name for the reader whose key is reader, in its own workspace: for a sentence the daemon writes to one reader.
func For(q Q, reader, key string) string {
	r, err := Of(q, reader, "")
	if err != nil {
		return key
	}
	return Name(q, r, key)
}

var (
	refRe = regexp.MustCompile(`<@([a-z]+[0-9]*)>`)
	// MentionRe is an @word where a mention may start: not inside a word or an address like a@b.
	MentionRe = regexp.MustCompile(`(^|[^A-Za-z0-9_.@<-])@([A-Za-z0-9][A-Za-z0-9_.-]*(?:/[A-Za-z0-9][A-Za-z0-9_.-]*)?)`)
)

// Render is text for r: each <@key> becomes @ and the name r would use for that key.
func Render(q Q, r Who, text string) string {
	if !strings.Contains(text, "<@") {
		return text
	}
	return refRe.ReplaceAllStringFunc(text, func(m string) string {
		key := refRe.FindStringSubmatch(m)[1]
		if _, _, ok := actor.Parse(key); !ok {
			return m
		}
		return "@" + Name(q, r, key)
	})
}

// RenderFor is Render for the reader whose key is reader: for text written for one reader that no rpc reply or delivery renders (a
// prompt file, a system prompt).
func RenderFor(q Q, reader, text string) string {
	r, err := Of(q, reader, "")
	if err != nil {
		return text
	}
	return Render(q, r, text)
}

// Mentions is text as it is stored: each @word that resolves for writer becomes <@key>. An @word that does not resolve stays text.
func Mentions(q Q, writer Who, text string) (string, error) {
	var failed error
	out := MentionRe.ReplaceAllStringFunc(text, func(m string) string {
		s := MentionRe.FindStringSubmatch(m)
		word := strings.TrimRight(s[2], ".-") // a sentence's full stop is not part of the name
		key, err := Resolve(q, writer, word)
		// "@lead/x" with a path after the name: the name before it. Not a workspace's name, so a misspelt "@blog/desginer" stays text.
		if before, _, slashed := strings.Cut(word, "/"); slashed && err != nil && !isWorkspace(q, before) {
			word = before
			key, err = Resolve(q, writer, word)
		}
		var refused *Refusal
		if errors.As(err, &refused) || key == "" {
			return m
		}
		if err != nil {
			failed = err
			return m
		}
		return s[1] + Ref(key) + s[2][len(word):]
	})
	return out, failed
}

func isWorkspace(q Q, name string) bool {
	var n int
	return q.QueryRow("SELECT COUNT(*) FROM workspaces WHERE name = ?", name).Scan(&n) == nil && n > 0
}

// Refs is each key text names with <@key>, once, in order.
func Refs(text string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range refRe.FindAllStringSubmatch(text, -1) {
		if _, _, ok := actor.Parse(m[1]); ok && !seen[m[1]] {
			seen[m[1]] = true
			out = append(out, m[1])
		}
	}
	return out
}

// Lead is the first token of text when it is <@p…>: the comment is a note to that person and moves no turn.
func Lead(text string) string {
	t := strings.TrimLeft(text, " \t\r\n")
	m := refRe.FindStringSubmatchIndex(t)
	if m == nil || m[0] != 0 {
		return ""
	}
	return t[m[2]:m[3]]
}

// TaskPerson is the person task tid answers to: the person the task or its nearest parent answers to, else the person whose request it
// serves, else the owner of the agent that opened it, else the install's owner. A removed person stays the task's person: their work
// keeps their name, and Decider says who decides it now.
func TaskPerson(q Q, tid int64) (string, error) { return taskPerson(q, NewTask{}, tid) }

// NewTask is what TaskPerson reads of a task: who reports it and opened it, its parent and the task whose request it serves (0 for none).
type NewTask struct {
	Reporter, OpenedBy string
	Parent, Request    int64
}

// NewTaskPerson is TaskPerson of a task as t, which need not be opened yet.
func NewTaskPerson(q Q, t NewTask) (string, error) { return taskPerson(q, t, 0) }

// taskPerson is TaskPerson of task tid, or with tid 0 of a task as t.
func taskPerson(q Q, t NewTask, tid int64) (string, error) {
	who, err := ChainPerson(q, t, tid)
	if err != nil || who != "" {
		return who, err
	}
	return installOwner(q)
}

// ChainPerson is TaskPerson of task tid, or with tid 0 of a task as t, without the install's owner at its end: "" when nothing in the
// task's chain names a person.
func ChainPerson(q Q, t NewTask, tid int64) (string, error) {
	var who string
	err := q.QueryRow(`WITH RECURSIVE t0(reporter, opened_by, parent, request) AS (SELECT ?1, ?2, ?3, ?4 WHERE ?5 = 0
			UNION ALL SELECT COALESCE(reporter, ''), COALESCE(opened_by, ''), parent_task, request FROM tasks WHERE id = ?5),
		up(id, parent, d) AS (SELECT id, parent_task, 1 FROM tasks WHERE id = (SELECT parent FROM t0)
			UNION ALL SELECT t.id, t.parent_task, up.d + 1 FROM tasks t JOIN up ON t.id = up.parent)
		SELECT who FROM (SELECT 0 AS d, 0 AS o, COALESCE(NULLIF(reporter, ''), opened_by) AS who FROM t0
			UNION ALL SELECT 0, 1, COALESCE(NULLIF(r.reporter, ''), r.opened_by) FROM tasks r WHERE r.id = (SELECT request FROM t0)
			UNION ALL SELECT up.d, 0, COALESCE(NULLIF(t.reporter, ''), t.opened_by) FROM up JOIN tasks t ON t.id = up.id
			UNION ALL SELECT up.d, 1, COALESCE(NULLIF(r.reporter, ''), r.opened_by) FROM up JOIN tasks t ON t.id = up.id JOIN tasks r ON r.id = t.request
			UNION ALL SELECT 1e18, 2, a.owner FROM agents a WHERE 'a' || a.id = (SELECT opened_by FROM t0))
		WHERE who GLOB 'p[0-9]*' AND EXISTS (SELECT 1 FROM people p WHERE 'p' || p.id = who) ORDER BY d, o LIMIT 1`,
		t.Reporter, t.OpenedBy, t.Parent, t.Request, tid).Scan(&who)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return who, err
}

// Decider is the person a turn on task tid goes to: its TaskPerson, or the install's owner when that person was removed, so their task
// waits for an owner to decide rather than for no one.
func Decider(q Q, tid int64) (string, error) {
	who, err := TaskPerson(q, tid)
	if err != nil {
		return "", err
	}
	if role, err := PersonRole(q, who); err != nil || role != "" {
		return who, err
	}
	return installOwner(q)
}

// PersonRole is the role of key, a person on the board who was not removed: "owner" or "member"; "" for anyone else.
func PersonRole(q Q, key string) (string, error) {
	k, id, _ := actor.Parse(key)
	if k != actor.Person {
		return "", nil
	}
	var role string
	err := q.QueryRow("SELECT role FROM people WHERE id = ? AND removed_at IS NULL", id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return role, err
}

// IsOwner is whether key is a person with the owner role who was not removed.
func IsOwner(q Q, key string) (bool, error) {
	role, err := PersonRole(q, key)
	return role == "owner", err
}

// installOwner is the install's first owner, or OwnerKey on a board whose first start has not run.
func installOwner(q Q) (string, error) {
	who, err := actor.Owner(q)
	if errors.Is(err, actor.ErrNoOwner) {
		return actor.OwnerKey, nil
	}
	return who, err
}
