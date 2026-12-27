package chats

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// Roots are where a person's chats are kept: Claude Code's projects folder and Codex's sessions folder. Empty for one not kept.
type Roots struct {
	Claude, Codex string
}

// RootsOf are the person's own folders: CLAUDE_CONFIG_DIR (or ~/.claude) and CODEX_HOME (or ~/.codex), but never one inside
// handlineHome, where the agents' own accounts live.
func RootsOf(userHome, handlineHome string, getenv func(string) string) Roots {
	dir := func(env, fallback string) string {
		d := ""
		if getenv("HANDLINE_TEST_ROOT") == "" {
			d = getenv(env)
		}
		if d == "" {
			d = filepath.Join(userHome, fallback)
		}
		if inside(handlineHome, d) {
			return ""
		}
		return d
	}
	return Roots{
		Claude: join(dir("CLAUDE_CONFIG_DIR", ".claude"), "projects"),
		Codex:  join(dir("CODEX_HOME", ".codex"), "sessions"),
	}
}

func join(dir, name string) string {
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, name)
}

// inside is whether path is dir or under it.
func inside(dir, path string) bool {
	if dir == "" {
		return false
	}
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// Chat is one chat of the person's.
type Chat struct {
	ID       string    `json:"id"`
	Tool     string    `json:"tool"`
	Folder   string    `json:"folder"`
	Title    string    `json:"title"`
	Last     time.Time `json:"last"`
	Messages int       `json:"messages"`
	Branch   string    `json:"branch"`
	path     string
}

// Limits of a list.
const (
	MaxList   = 50
	MaxHits   = 30
	PageChars = 12000 // about three thousand tokens
)

// files are the chat files modified since, newest first.
func (r Roots) files(since time.Time) []file {
	var out []file
	add := func(pattern, tool string) {
		if pattern == "" {
			return
		}
		names, _ := filepath.Glob(pattern)
		for _, name := range names {
			if info, err := os.Stat(name); err == nil && !info.IsDir() && !info.ModTime().Before(since) {
				out = append(out, file{name, tool, info.ModTime()})
			}
		}
	}
	if r.Claude != "" {
		add(filepath.Join(r.Claude, "*", "*.jsonl"), Claude)
	}
	if r.Codex != "" {
		add(filepath.Join(r.Codex, "*", "*", "*", "rollout-*.jsonl"), Codex)
	}
	slices.SortFunc(out, func(a, b file) int { // equal times keep a fixed order by id, so a page can end between them
		if c := b.mod.Compare(a.mod); c != 0 {
			return c
		}
		return strings.Compare(b.key(), a.key())
	})
	return out
}

// key is the chat's id as its file's name gives it: the id a list names it by, and what chats.read finds it by.
func (f file) key() string {
	base := strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
	if f.tool == Codex {
		base = base[max(0, len(base)-36):] // rollout-<time>-<id>
	}
	return base
}

type file struct {
	path, tool string
	mod        time.Time
}

// head is the chat's meta and, when it is of a person's, whether its folder still exists and is in folder ("" for any).
func (f file) head(folder string) (Meta, bool) {
	var m Meta
	if stream(f.path, f.tool, func(got Meta) bool { m = got; return false }, nil) != nil {
		return m, false
	}
	if f.tool == Claude { // a resumed chat's first lines may carry the id it was resumed from: the file's name is the id read finds
		m.ID = strings.TrimSuffix(filepath.Base(f.path), ".jsonl")
	}
	if m.ID == "" || m.Skip || m.Folder == "" {
		return m, false
	}
	if info, err := os.Stat(m.Folder); err != nil || !info.IsDir() {
		return m, false
	}
	return m, folder == "" || inside(folder, m.Folder)
}

// List is the person's chats of the last since, newest first, at most MaxList; folder limits it to chats in that folder or under it.
// A before that is not zero lists only the chats after the cursor in that order: those last touched before it, and, when beforeID
// is the id of the last chat of the page held, those touched at that very time with a smaller id.
func (r Roots) List(folder string, since, before time.Time, beforeID string) []Chat {
	var out []Chat
	listed := map[string]bool{}
	for _, f := range r.files(since) {
		if !before.IsZero() && (f.mod.After(before) || f.mod.Equal(before) && (beforeID == "" || f.key() >= beforeID)) {
			continue
		}
		m, ok := f.head(folder)
		if !ok || listed[m.ID] { // a resumed chat is kept in two folders: its newest copy is the one listed
			continue
		}
		listed[m.ID] = true
		c := Chat{ID: m.ID, Tool: f.tool, Folder: m.Folder, Branch: m.Branch, Last: f.mod, path: f.path}
		err := stream(f.path, f.tool, nil, func(it Item) bool {
			switch it.Kind {
			case KindYou:
				if c.Title == "" {
					c.Title = title(it.Text)
				}
				c.Messages++
			case KindAgent:
				c.Messages++
			}
			return true
		})
		if err != nil {
			continue
		}
		out = append(out, c)
		if len(out) == MaxList {
			break
		}
	}
	return out
}

// title is a chat's first ask as a line of at most eighty characters.
func title(text string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(text), "\n")
	if r := []rune(line); len(r) > 80 {
		return string(r[:80]) + "…"
	}
	return line
}

// ErrNotFound is for an id no chat has.
var ErrNotFound = errors.New("no chat has that id")

// ErrBadPage is for a page the chat does not have.
var ErrBadPage = errors.New("no such page")

// find is the file of the chat with id (or an id starting with it, eight characters at least, naming one chat).
func (r Roots) find(id string) (file, error) {
	if len(id) < 8 || strings.ContainsAny(id, `*?[]/\`) {
		return file{}, fmt.Errorf("%w: give the id from the list, eight characters at least", ErrNotFound)
	}
	var found []file
	var names []string
	for _, f := range r.files(time.Time{}) {
		base := f.key()
		if strings.HasPrefix(base, id) {
			found, names = append(found, f), append(names, base)
		}
	}
	switch {
	case len(found) == 0:
		return file{}, ErrNotFound
	case len(slices.Compact(slices.Sorted(slices.Values(names)))) == 1:
		return found[0], nil // a chat kept in two folders (a resume): the newest copy
	}
	return file{}, fmt.Errorf("several chats start with %s; give more of the id", id)
}

// Page is one page of a read chat.
type Page struct {
	ID, Tool, Folder, Title string
	Pages, Number           int
	Text                    string
}

// paged calls fn with each item and the number of the page it falls on (from 1), and returns the pages there are.
func paged(f file, fn func(page int, it Item)) (pages int, m Meta, err error) {
	page, size := 1, 0
	err = stream(f.path, f.tool, func(got Meta) bool { m = got; return true }, func(it Item) bool {
		n := len(it.Line()) + 1
		if size > 0 && size+n > PageChars {
			page, size = page+1, 0
		}
		size += n
		fn(page, it)
		return true
	})
	return page, m, err
}

// Read is page number (from 1) of the chat with id.
func (r Roots) Read(id string, number int) (Page, error) {
	f, err := r.find(id)
	if err != nil {
		return Page{}, err
	}
	var text strings.Builder
	var first string
	pages, m, err := paged(f, func(page int, it Item) {
		if it.Kind == KindYou && first == "" {
			first = title(it.Text)
		}
		if page == number {
			text.WriteString(it.Line() + "\n")
		}
	})
	if err != nil {
		return Page{}, err
	}
	if number < 1 || number > pages {
		return Page{}, fmt.Errorf("%w: page %d, this chat has %d", ErrBadPage, number, pages)
	}
	return Page{ID: m.ID, Tool: f.tool, Folder: m.Folder, Title: first, Pages: pages, Number: number, Text: text.String()}, nil
}

// Hit is a line of a chat that has the words searched for.
type Hit struct {
	ID     string `json:"id"`
	Tool   string `json:"tool"`
	Folder string `json:"folder"`
	Page   int    `json:"page"`
	Line   string `json:"line"`
}

// Search is the lines, in the chats of the last since, that hold every one of words (any case), at most MaxHits.
func (r Roots) Search(words []string, folder string, since time.Time) []Hit {
	var hits []Hit
	for _, w := range words {
		if strings.TrimSpace(w) == "" {
			return nil
		}
	}
	seen := map[string]bool{}
	for _, f := range r.files(since) {
		m, ok := f.head(folder)
		if !ok || seen[m.ID] {
			continue
		}
		seen[m.ID] = true
		if _, _, err := paged(f, func(page int, it Item) {
			line := it.Line()
			low := strings.ToLower(line)
			at := -1
			for _, w := range words {
				i := strings.Index(low, strings.ToLower(w))
				if i < 0 {
					return
				}
				if at < 0 {
					at = i
				}
			}
			if len(hits) < MaxHits {
				hits = append(hits, Hit{ID: m.ID, Tool: f.tool, Folder: m.Folder, Page: page, Line: around(line, at)})
			}
		}); err != nil {
			continue
		}
		if len(hits) >= MaxHits {
			break
		}
	}
	return hits
}

// around is about 160 characters of line around byte at.
func around(line string, at int) string {
	runes := []rune(line)
	pos := len([]rune(line[:min(at, len(line))]))
	from := max(0, pos-60)
	to := min(len(runes), from+160)
	out := strings.ReplaceAll(string(runes[from:to]), "\n", " ")
	if from > 0 {
		out = "…" + out
	}
	if to < len(runes) {
		out += "…"
	}
	return out
}
