package chatrelay

import (
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/holder"
)

const settledKept = 256

type preparedLine struct {
	line string
}

// unsettledLine is the line sent as of, when what became of it is not known.
func (r *relay) unsettledLine(of string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	line, ok := r.unsettled[of]
	return line.line, ok
}

// keepUnsettled retains the last settled lines too: a successful runner reply may be lost before the local caller receives it.
// Unsettled lines are never evicted by unrelated settled writes.
func (r *relay) keepUnsettled(of, line string, rep holder.Reply) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if rep.Replaced {
		instance, _, _ := strings.Cut(of, "\x00")
		prefix := instance + "\x00"
		for key := range r.unsettled {
			if strings.HasPrefix(key, prefix) {
				delete(r.unsettled, key)
			}
		}
		r.settled = slices.DeleteFunc(r.settled, func(key string) bool { return strings.HasPrefix(key, prefix) })
		return
	}
	if rep.Err != "" && !rep.Unsettled {
		return
	}
	if r.unsettled == nil {
		r.unsettled = map[string]preparedLine{}
	}
	r.settled = slices.DeleteFunc(r.settled, func(key string) bool { return key == of })
	r.unsettled[of] = preparedLine{line: line}
	if !rep.Unsettled {
		r.settled = append(r.settled, of)
		if len(r.settled) > settledKept {
			delete(r.unsettled, r.settled[0])
			r.settled = r.settled[1:]
		}
	}
}
