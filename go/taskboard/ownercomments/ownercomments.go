// Package ownercomments keeps, where no agent can write, which comments an owner wrote on which open task: the daemon records one when
// it adds a comment for a caller it proved an owner, so an agent that names an owner's comment as their OK of a change is checked
// against this, never against the board's rows, which any agent can write. A task's records go once it is done or thrown away: its
// comments can approve nothing then. Only the daemon writes it (an agent's session is refused), and mu orders its writes within that one
// process.
package ownercomments

import (
	"strconv"
	"strings"
	"sync"

	"github.com/handline/handline/go/kit/protected"
)

// namespace holds one entry a task, named by its number: a line "<comment> <author>" for each owner comment on it.
const namespace = "owner-comments"

// mu orders the read and rewrite of a task's entry.
var mu sync.Mutex

// Keep records comment mid on task tid as written by author, an owner the daemon proved.
func Keep(home string, tid, mid int64, author string) error {
	mu.Lock()
	defer mu.Unlock()
	lines := read(home, tid)
	lines = append(drop(lines, mid), strconv.FormatInt(mid, 10)+" "+author)
	return protected.New(home).Put(namespace, strconv.FormatInt(tid, 10), strings.Join(lines, "\n"))
}

// Drop forgets comment mid of task tid: it was deleted.
func Drop(home string, tid, mid int64) error {
	mu.Lock()
	defer mu.Unlock()
	lines := read(home, tid)
	kept := drop(lines, mid)
	if len(kept) == len(lines) {
		return nil
	}
	if len(kept) == 0 {
		return protected.New(home).Delete(namespace, strconv.FormatInt(tid, 10))
	}
	return protected.New(home).Put(namespace, strconv.FormatInt(tid, 10), strings.Join(kept, "\n"))
}

// Forget drops every record of task tid: it is done or thrown away.
func Forget(home string, tid int64) error {
	mu.Lock()
	defer mu.Unlock()
	if read(home, tid) == nil { // most tasks have none: no write
		return nil
	}
	return protected.New(home).Delete(namespace, strconv.FormatInt(tid, 10))
}

// Author is the owner who wrote comment mid on task tid; ok is false when no record says an owner did.
func Author(home string, tid, mid int64) (author string, ok bool) {
	mu.Lock()
	defer mu.Unlock()
	id := strconv.FormatInt(mid, 10)
	for _, l := range read(home, tid) {
		if c, a, found := strings.Cut(l, " "); found && c == id && a != "" {
			return a, true
		}
	}
	return "", false
}

func read(home string, tid int64) []string {
	v, ok := protected.New(home).Get(namespace, strconv.FormatInt(tid, 10))
	if !ok || v == "" {
		return nil
	}
	return strings.Split(v, "\n")
}

func drop(lines []string, mid int64) []string {
	id := strconv.FormatInt(mid, 10) + " "
	var out []string
	for _, l := range lines {
		if !strings.HasPrefix(l, id) {
			out = append(out, l)
		}
	}
	return out
}
