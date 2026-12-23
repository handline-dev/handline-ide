// Package chats reads the Claude Code and Codex chats a person has on this machine: a list of them, one read as condensed pages of
// what was said and done, and a search across them. The chat files are streamed a line at a time and only an allowlist of their
// fields is read, so tool output, thinking, system text and the environment never reach what is returned.
package chats

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

// Tools a chat can be of.
const (
	Claude = "claude"
	Codex  = "codex"
)

// Item kinds: what the person said, what the agent said, and one line for each thing the agent did.
const (
	KindYou    = "you"
	KindAgent  = "agent"
	KindRan    = "ran"
	KindEdited = "edited"
	KindRead   = "read"
	KindUsed   = "used"
)

// Item is one thing in a chat, condensed.
type Item struct {
	Kind, Text string
}

// Line is the item as one readable line (a message may run over several).
func (i Item) Line() string { return i.Kind + ": " + i.Text }

// Meta is what a chat file says about the chat as a whole.
type Meta struct {
	ID, Folder, Branch string
	// Skip is true for a chat a program ran with -p or the SDK (or codex exec), which is no conversation of the person's.
	Skip bool
}

const (
	maxLine   = 16 << 20 // a line longer than this is not read (a pasted picture)
	maxText   = 3000     // runes of one message kept
	maxAction = 200      // runes of one tool line kept
)

// each calls fn for each line of the file, dropping a line longer than maxLine; fn returning false stops.
func each(path string, fn func(line []byte) bool) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 1<<20)
	var line []byte
	tooLong := false
	for {
		chunk, err := r.ReadSlice('\n')
		if !tooLong {
			line = append(line, chunk...)
			tooLong = len(line) > maxLine
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil && err != io.EOF {
			return err
		}
		if !tooLong && len(bytes.TrimSpace(line)) > 0 && !fn(line) {
			return nil
		}
		line, tooLong = line[:0], false
		if err == io.EOF {
			return nil
		}
	}
}

// stream calls meta once the file has said what the chat is (before that line's items) and item for each condensed item; either
// returns false to stop.
func stream(path, tool string, meta func(Meta) bool, item func(Item) bool) error {
	var p parser = &claudeParser{}
	if tool == Codex {
		p = &codexParser{}
	}
	sent := false
	return each(path, func(line []byte) bool {
		items := p.parse(line)
		if m := p.meta(); m.seen && !sent {
			sent = true
			if meta != nil && !meta(m.Meta) {
				return false
			}
		}
		for _, it := range items {
			if item != nil && !item(it) {
				return false
			}
		}
		return true
	})
}

type parser interface {
	parse(line []byte) []Item
	meta() metaState
}

type metaState struct {
	Meta
	seen bool
}

var reminder = regexp.MustCompile(`(?s)<system-reminder>.*?</system-reminder>`)

// systemTags start a person-role message that is Claude Code's own: a slash command's echo, a background task's notice.
var systemTags = []string{"<command-name>", "<command-message>", "<local-command", "<task-notification", "<bash-input>", "<bash-stdout>",
	"<ide_", "<environment_context>", "<user-prompt-submit-hook>", "Caveat: The messages below"}

// humanText is text as the person said it: system reminders cut out, "" for a message that is system text.
func humanText(text string) string {
	text = strings.TrimSpace(reminder.ReplaceAllString(text, ""))
	for _, tag := range systemTags {
		if strings.HasPrefix(text, tag) {
			return ""
		}
	}
	return clip(text, maxText)
}

// clip is s cut to n runes, saying how much was left out.
func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	cut := []rune(s)
	return string(cut[:n]) + " … (" + itoa(len(cut)-n) + " more characters)"
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// action is a tool line: the first line of what the agent ran or touched.
func action(kind, text string) Item {
	text, _, _ = strings.Cut(strings.TrimSpace(text), "\n")
	if utf8.RuneCountInString(text) > maxAction {
		text = string([]rune(text)[:maxAction]) + "…"
	}
	return Item{kind, text}
}

// claudeParser reads a Claude Code transcript's lines.
type claudeParser struct{ m metaState }

func (p *claudeParser) meta() metaState { return p.m }

type claudeRecord struct {
	Type             string `json:"type"`
	IsSidechain      bool   `json:"isSidechain"`
	IsMeta           bool   `json:"isMeta"`
	IsCompactSummary bool   `json:"isCompactSummary"`
	IsAPIError       bool   `json:"isApiErrorMessage"`
	Cwd              string `json:"cwd"`
	GitBranch        string `json:"gitBranch"`
	SessionID        string `json:"sessionId"`
	Entrypoint       string `json:"entrypoint"`
	Origin           *struct {
		Kind string `json:"kind"`
	} `json:"origin"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type claudeBlock struct {
	Type  string `json:"type"`
	Text  string `json:"text"`
	Name  string `json:"name"`
	Input struct {
		Command      string `json:"command"`
		FilePath     string `json:"file_path"`
		NotebookPath string `json:"notebook_path"`
	} `json:"input"`
}

func (p *claudeParser) parse(line []byte) []Item {
	if !bytes.Contains(line, []byte(`"type":"user"`)) && !bytes.Contains(line, []byte(`"type":"assistant"`)) {
		return nil
	}
	var rec claudeRecord
	if json.Unmarshal(line, &rec) != nil || (rec.Type != "user" && rec.Type != "assistant") {
		return nil
	}
	if !p.m.seen {
		p.m.seen = true
		p.m.ID, p.m.Folder, p.m.Branch = rec.SessionID, rec.Cwd, rec.GitBranch
		p.m.Skip = strings.HasPrefix(rec.Entrypoint, "sdk")
	}
	if rec.IsSidechain || rec.IsMeta || rec.IsCompactSummary || rec.IsAPIError {
		return nil
	}
	if rec.Type == "user" {
		if rec.Origin != nil && rec.Origin.Kind != "human" {
			return nil
		}
		return rec.person()
	}
	return rec.agent()
}

func (r claudeRecord) person() []Item {
	var text string
	if json.Unmarshal(r.Message.Content, &text) != nil {
		var blocks []claudeBlock
		if json.Unmarshal(r.Message.Content, &blocks) != nil {
			return nil
		}
		var parts []string
		for _, b := range blocks {
			if b.Type == "text" {
				parts = append(parts, b.Text)
			}
		}
		text = strings.Join(parts, "\n")
	}
	if text = humanText(text); text != "" {
		return []Item{{KindYou, text}}
	}
	return nil
}

func (r claudeRecord) agent() []Item {
	var blocks []claudeBlock
	if json.Unmarshal(r.Message.Content, &blocks) != nil {
		return nil
	}
	var out []Item
	for _, b := range blocks {
		switch b.Type {
		case "text":
			if t := clip(b.Text, maxText); t != "" {
				out = append(out, Item{KindAgent, t})
			}
		case "tool_use":
			switch b.Name {
			case "Bash":
				out = append(out, action(KindRan, b.Input.Command))
			case "Edit", "Write", "MultiEdit":
				out = append(out, action(KindEdited, b.Input.FilePath))
			case "NotebookEdit":
				out = append(out, action(KindEdited, b.Input.NotebookPath))
			case "Read":
				out = append(out, action(KindRead, b.Input.FilePath))
			default:
				out = append(out, action(KindUsed, b.Name))
			}
		}
	}
	return out
}

// codexParser reads a Codex rollout's lines: the completed items of its event messages.
type codexParser struct{ m metaState }

func (p *codexParser) meta() metaState { return p.m }

type codexRecord struct {
	Type    string `json:"type"`
	Payload struct {
		Type         string `json:"type"`
		ID           string `json:"id"`
		Cwd          string `json:"cwd"`
		Source       any    `json:"source"`
		ThreadSource string `json:"thread_source"`
		Git          struct {
			Branch string `json:"branch"`
		} `json:"git"`
		Item codexItem `json:"item"`
	} `json:"payload"`
}

type codexItem struct {
	Type    string         `json:"type"`
	Kind    string         `json:"kind"`
	Query   string         `json:"query"`
	Command []string       `json:"command"`
	Content []codexText    `json:"content"`
	Changes map[string]any `json:"changes"`
}

type codexText struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

func (p *codexParser) parse(line []byte) []Item {
	if !bytes.Contains(line, []byte(`"session_meta"`)) && !bytes.Contains(line, []byte(`"item_completed"`)) {
		return nil
	}
	var rec codexRecord
	if json.Unmarshal(line, &rec) != nil {
		return nil
	}
	pl := rec.Payload
	switch {
	case rec.Type == "session_meta":
		p.m.seen = true
		p.m.ID, p.m.Folder, p.m.Branch = pl.ID, pl.Cwd, pl.Git.Branch
		src, _ := pl.Source.(string)
		p.m.Skip = src == "exec" || (pl.ThreadSource != "" && pl.ThreadSource != "user")
	case rec.Type == "event_msg" && pl.Type == "item_completed":
		return pl.Item.items()
	}
	return nil
}

func (it codexItem) text() string {
	var parts []string
	for _, c := range it.Content {
		if strings.EqualFold(c.Type, "text") {
			parts = append(parts, c.Text)
		}
	}
	return strings.Join(parts, "\n")
}

func (it codexItem) items() []Item {
	switch it.Type {
	case "UserMessage":
		if t := humanText(it.text()); t != "" {
			return []Item{{KindYou, t}}
		}
	case "AgentMessage":
		if t := clip(it.text(), maxText); t != "" {
			return []Item{{KindAgent, t}}
		}
	case "CommandExecution":
		if n := len(it.Command); n > 0 {
			return []Item{action(KindRan, it.Command[n-1])} // ["/bin/zsh", "-lc", "<the command>"]
		}
	case "FileChange":
		var out []Item
		for _, name := range sortedKeys(it.Changes) {
			out = append(out, action(KindEdited, name))
		}
		return out
	case "Extension":
		if it.Query != "" {
			return []Item{action(KindUsed, it.Kind+" "+it.Query)}
		}
		return []Item{action(KindUsed, it.Kind)}
	}
	return nil
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
