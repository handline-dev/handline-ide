// Package prompts is an agent's questions to a person, one open at a time, each kept as a prompt_blocks row the app reads and answers.
//
// A row is raised by the call that asks and waits on it: the PermissionRequest hook's permission.ask, or a Chat session's stream. An
// answer names its row by id and is handed to that call; an answer to a row already answered or gone is refused as settled, with how
// it ended.
package prompts

import (
	"context"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// StaleS is how old a row's last_seen may be before it no longer counts as a prompt on screen: a watch that stopped, or a screen
// it cannot read, must not leave a prompt showing for good.
const StaleS = 10

// Env is what the prompt code works on.
type Env struct {
	DB    *sql.DB
	Home  string
	Now   func() time.Time
	Trust *team.Trust
	// Refresh is how often a waiting hook call marks its question seen and looks for its agent having moved on; zero is StaleS/3 seconds.
	Refresh time.Duration
	// TakeBack is how long an answer to an open row no call waits on waits for a call to take it back; zero is StaleS seconds.
	TakeBack time.Duration
	// Changed is told agent's name once one of its prompt rows has opened or gone, so its view follows the card at once. Nil tells nothing.
	Changed func(agent string)
	// Chat is whether agent's session runs in Chat mode now, so its asks come on its stream and the hook's are not raised. Nil knows none.
	Chat func(agent string) bool
	// AtDialog is whether agent waits on a person at its own dialog now, as its row says it. Nil knows none.
	AtDialog func(agent string) bool
	// Emit puts an event on a topic: access.changed once a rule is kept. Nil emits nothing.
	Emit func(topic, typ string, data map[string]any) error
	// Started is when this daemon started, and Stopping is closed once it stops: a wait that ends then leaves its row open for the
	// call that asks again of the next daemon, which has StaleS from its own start to take it back.
	Started  time.Time
	Stopping <-chan struct{}

	hooks hookWaits
	// answering makes an answer's hand-over and its record one step, so a second answer to the row finds it settled.
	answering sync.Mutex
	// graceMu guards graceFrom: by agent, when its asks were last given again (its Chat reader opened, or went with an ask waiting),
	// so its open rows have StaleS from then to be taken back.
	graceMu   sync.Mutex
	graceFrom map[string]int64
}

// ReaderOpened is told that agent's Chat reader opened: the asks its holder gives again have StaleS from now to take their rows back.
func (e *Env) ReaderOpened(agent string) { e.graceStarts(agent, e.now().Unix()) }

func (e *Env) graceStarts(agent string, at int64) {
	e.graceMu.Lock()
	defer e.graceMu.Unlock()
	if e.graceFrom == nil {
		e.graceFrom = map[string]int64{}
	}
	e.graceFrom[agent] = at
}

// graceOver is whether agent's open rows that no call waits on are past being taken back at now.
func (e *Env) graceOver(agent string, now int64) bool {
	e.graceMu.Lock()
	from := e.graceFrom[agent]
	e.graceMu.Unlock()
	if !e.Started.IsZero() {
		from = max(from, e.Started.Unix())
	}
	return now >= from+StaleS
}

func (e *Env) stopping() bool {
	select {
	case <-e.Stopping:
		return true
	default:
		return false
	}
}

func (e *Env) changed(agent string) {
	if e.Changed != nil {
		e.Changed(agent)
	}
}

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

// Block is a prompt_blocks row, panel and detail decoded.
type Block struct {
	ID                  int64
	Agent, Kind         string
	Fingerprint, Title  string
	Panel               []string
	Detail              map[string]any
	Answerable          bool
	FirstSeen, LastSeen int64
	GoneAt              sql.NullInt64
	// AnsweredAt is when an answer reached its call; Label how the row ended and By who answered it.
	AnsweredAt sql.NullInt64
	AnswerOK   sql.NullBool
	Label, By  sql.NullString
}

// Settled is whether b is gone, or answered with the answer reaching its call: no answer reaches it any more.
func (b *Block) Settled() bool {
	return b.GoneAt.Valid || b.AnsweredAt.Valid && b.AnswerOK.Valid && b.AnswerOK.Bool
}

const blockCols = "id, agent, kind, fingerprint, title, panel, detail, answerable, first_seen, last_seen, gone_at, answered_at, " +
	"answer_ok, answer_label, answer_by"

func scanBlock(r interface{ Scan(...any) error }) (*Block, error) {
	var b Block
	var panel, detail string
	var answerable int64
	if err := r.Scan(&b.ID, &b.Agent, &b.Kind, &b.Fingerprint, &b.Title, &panel, &detail, &answerable,
		&b.FirstSeen, &b.LastSeen, &b.GoneAt, &b.AnsweredAt, &b.AnswerOK, &b.Label, &b.By); err != nil {
		return nil, err
	}
	b.Answerable = answerable != 0
	json.Unmarshal([]byte(panel), &b.Panel)
	json.Unmarshal([]byte(detail), &b.Detail)
	if b.Panel == nil {
		b.Panel = []string{}
	}
	if b.Detail == nil {
		b.Detail = map[string]any{}
	}
	return &b, nil
}

// OpenOf is agent's open prompt row, refreshed or not; nil when there is none.
func (e *Env) OpenOf(agent string) (*Block, error) {
	b, err := scanBlock(e.DB.QueryRow("SELECT "+blockCols+" FROM prompt_blocks WHERE agent = ? AND gone_at IS NULL", agent))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// OpenBlockOf is agent's open block, when the watch has refreshed it within StaleS.
func (e *Env) OpenBlockOf(agent string) (*Block, error) {
	b, err := e.OpenOf(agent)
	if err != nil || b == nil || e.now().Unix()-b.LastSeen > StaleS {
		return nil, err
	}
	return b, nil
}

// named is agent's row whose id (fingerprint) is prompt, open or settled; nil when there is none.
func (e *Env) named(agent, prompt string) (*Block, error) {
	b, err := scanBlock(e.DB.QueryRowContext(context.Background(), "SELECT "+blockCols+
		" FROM prompt_blocks WHERE agent = ? AND fingerprint = ? ORDER BY id DESC LIMIT 1", agent, prompt))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return b, err
}

func (e *Env) get(id int64) (*Block, error) {
	b, err := scanBlock(e.DB.QueryRow("SELECT "+blockCols+" FROM prompt_blocks WHERE id = ?", id))
	if err == sql.ErrNoRows {
		return nil, nil
	}
	return b, err
}

// Fingerprint is the identity of what a screen block says: its kind and panel text.
func Fingerprint(kind string, panel []string) string {
	sum := sha1.Sum([]byte(strings.Join(append([]string{kind}, panel...), "\n")))
	return hex.EncodeToString(sum[:])
}

// vendorOf is the vendor an agent runs under; an unreadable agent file is not a dialog, and reads as the default.
func (e *Env) vendorOf(agent string) string {
	cfg, err := team.NewRoster(e.Home).Read(agent)
	if err != nil {
		return team.DefaultVendor
	}
	if v, _ := cfg["vendor"].(string); v != "" {
		return v
	}
	return team.DefaultVendor
}

// settledError is the refusal for an answer to row b, answered or gone: nothing was sent, and the prompt carries how it ended. choice is
// what the call asked for; the end is the same one when the row's label says so.
func settledError(b *Block, choice any) *rpc.Error {
	label, by := any(nil), any(nil)
	if b.Label.Valid {
		label = b.Label.String
	}
	if b.By.Valid && b.By.String != "" {
		by = b.By.String
	}
	end := rpc.Settled{Outcome: "ended"}
	if b.Label.Valid && b.Label.String != "" {
		end.Outcome = strings.ToLower(b.Label.String)
	}
	if b.By.Valid {
		end.By = b.By.String
	}
	switch {
	case b.AnsweredAt.Valid:
		end.At = b.AnsweredAt.Int64
	case b.GoneAt.Valid:
		end.At = b.GoneAt.Int64
	}
	switch choice {
	case "allow":
		end.Same = strings.HasPrefix(end.Outcome, "allowed")
	case "always":
		end.Same = end.Outcome == "allowed always"
	case "deny":
		end.Same = end.Outcome == "denied"
	}
	err := rpc.SettledRefusal(end)
	err.Data["prompt"] = map[string]any{"id": b.Fingerprint, "answer_label": label, "answer_by": by}
	return err
}

// New is the prompt code of one daemon.
func New(db *sql.DB, home string) *Env {
	return &Env{DB: db, Home: home, Trust: team.NewTrust(home)}
}
