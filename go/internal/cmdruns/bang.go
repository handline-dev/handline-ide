package cmdruns

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
)

// The founder's `!` message to an agent (chat.send) runs its command in a window beside the agent, as the message's BangBlock. Its end is
// not told to the agent: the run keeps its window's last rows, and his next message to the agent carries it, as Claude Code's own
// `!` puts a command's output into the context without a turn.

// OutputRows and maxOutput bound what a founder's command or a run proposal keeps of its window.
const (
	OutputRows = 200
	maxOutput  = 20000
)

// image is a Markdown image or link at the start of a text: a message that starts with one is no command.
var image = regexp.MustCompile(`^!\[[^\]\n]*\]\(`)

// IsCommand is whether a message body is a `!` command: it starts with `!`, and not as a Markdown image.
func IsCommand(body string) bool { return strings.HasPrefix(body, "!") && !image.MatchString(body) }

// BangBlock is the block of the founder's `!` message id.
func BangBlock(id int64) Block { return Block{Message: id, N: bangFrom} }

// commandBy is the key of the person whose `!` message r ran, "" when r is no person's command.
func commandBy(q db.Q, r Run) (string, error) {
	b, ok := ParseBlock(r.Block)
	if !ok || b != BangBlock(b.Message) || r.Agent == "" {
		return "", nil
	}
	var requester, target, body string
	err := q.QueryRow("SELECT requester, target, body FROM requests WHERE id = ?", b.Message).Scan(&requester, &target, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil || !actor.IsPerson(requester) || target != r.Agent || !IsCommand(body) {
		return "", err
	}
	return requester, nil
}

// kept is what a founder's command or a run proposal keeps of its window's rows: their end, up to maxOutput characters.
func kept(rows []string) string {
	out := strings.TrimRight(textsafe.Lines(strings.Join(rows, "\n")), "\n ")
	if rs := []rune(out); len(rs) > maxOutput {
		out = string(rs[len(rs)-maxOutput:])
	}
	return out
}

// Carry gives message rid of the founder's to agent each founder's command of agent that ended and no message carried yet. It runs in the
// transaction that writes rid, so a run is carried once, by the first message written after it ended.
func Carry(q db.Q, agent string, rid int64) error {
	all, err := All(q)
	if err != nil {
		return err
	}
	for _, r := range all {
		if r.Agent != agent || r.State == "running" || r.Carried != 0 {
			continue
		}
		if who, err := commandBy(q, r); err != nil {
			return err
		} else if who == "" {
			continue
		}
		r.Carried = rid
		enc, _ := json.Marshal(r)
		if _, err := db.ReplaceMetaIf(q, prefix+r.Block, string(enc), db.KV{K: "started", V: r.Started}); err != nil {
			return err
		}
	}
	return nil
}

// Uncarry gives back the runs message rid carried, for the next message: rid never reached the agent.
func Uncarry(q db.Q, rid int64) error {
	all, err := All(q)
	if err != nil {
		return err
	}
	for _, r := range all {
		if r.Carried != rid {
			continue
		}
		r.Carried = 0
		enc, _ := json.Marshal(r)
		if _, err := db.ReplaceMetaIf(q, prefix+r.Block, string(enc), db.KV{K: "started", V: r.Started}); err != nil {
			return err
		}
	}
	return nil
}

// Carried is what message rid carries above its words: a paragraph for each run Carry gave it, oldest start first; "" for none.
func Carried(q db.Q, rid int64) (string, error) {
	all, err := All(q)
	if err != nil {
		return "", err
	}
	sort.SliceStable(all, func(i, j int) bool { return all[i].Started < all[j].Started })
	var parts []string
	for _, r := range all {
		if r.Carried != rid {
			continue
		}
		who, err := commandBy(q, r)
		if err != nil {
			return "", err
		}
		if who == "" {
			continue
		}
		line := fmt.Sprintf("Before this, %s ran in your worktree: `%s`, ", addr.Ref(who), shownCommand(r.Command))
		if r.Exit == nil {
			parts = append(parts, line+"stopped")
			continue
		}
		line += fmt.Sprintf("exit %d", *r.Exit)
		rows := strings.Split(r.Output, "\n")
		if out := tailText(rows[max(len(rows)-TailRows, 0):]); strings.TrimSpace(out) != "" {
			// in Claude Code's own tags for a `!` command's output, so nothing it printed reads as his words below it
			line += "\n<bash-stdout>\n" + out + "\n</bash-stdout>"
		}
		parts = append(parts, line)
	}
	return strings.Join(parts, "\n\n"), nil
}
