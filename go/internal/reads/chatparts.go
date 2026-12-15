package reads

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/requestref"
)

// A part is the stretch of an agent's chat that begins when the agent is given something, and is what chat.page and chat.locate never cut.

const (
	pageParts = 8   // the parts of a page with no limit given
	pageSteps = 400 // a page that has this many steps takes no more parts
)

// beginsPart is the one rule for the requests that begin a part of their target's chat: a person's message, or a task delivered to it, from
// the request's row alone. It begins at the time the request is listed at, so one still waiting in the queue already begins its part: lines
// would else move to it once it is typed. One taken back or refused before the agent had it (typed, landed or read) begins none; one it had still does.
var beginsPart = "((" + actor.PersonSQL("requester") + " OR kind = 'task') AND (typed_at IS NOT NULL OR NOT " + db.NeverReached("") + "))"

// partStart is the request that begins a part, at its time: parts are in the order of both, since a message put back keeps the time it was
// written at under a new id. The zero one begins the part of the lines before any request.
type partStart struct{ ts, id int64 }

func (a partStart) before(b partStart) bool { return a.ts < b.ts || a.ts == b.ts && a.id < b.id }

// parts are an agent's parts, oldest first, with what each holds for who reads.
type parts struct {
	agent    string
	at       []partStart
	steps    []int   // the tool calls, thinking blocks and replies of each
	messages [][]any // the ids of the messages listed in each
	whole    bool    // at reaches the chat's start; else it begins at some later part, and lines before that one are not counted
	end      int     // the parts a page may take: all of them, or those before the cursor, whose own part is then the last of at
	private  error   // why the reader may not see the agent's session (requestref.SessionRefusal): its messages alone
}

// pageBefore are the newest parts before a cursor (nil: of the chat) with the first part of the page that ends at the last of them. It reads
// back only as far as the page needs: a long chat's messages are tested one by one (chatLists).
func (c *chat) pageBefore(agent string, before *partStart, limit int) (ps *parts, lo int, err error) {
	for back := 4 * limit; ; back *= 8 {
		if ps, err = c.partsOf(agent, before, back); err != nil {
			return nil, 0, err
		}
		// A part in the second at begins with may not be read whole.
		if lo = ps.take(ps.end-1, older, limit, pageSteps); ps.whole || ps.at[lo].ts > ps.at[0].ts {
			return ps, lo, nil
		}
	}
}

// partsOf are the newest most of agent's parts, 0 for all, up to before when it is given.
func (c *chat) partsOf(agent string, before *partStart, most int) (*parts, error) {
	ps := &parts{agent: agent, private: requestref.SessionRefusal(c.e.DB, c.viewer, agent)}
	if refused := (*rpc.Error)(nil); ps.private != nil && !errors.As(ps.private, &refused) {
		return nil, ps.private
	}
	cut := partStart{math.MaxInt64, math.MaxInt64}
	if before != nil {
		cut = *before
	}
	if most == 0 {
		most = -1 // no limit
	}
	starts, err := query(c.e.DB, "SELECT id, ts FROM requests WHERE target = ? AND "+beginsPart+
		" AND (ts < ? OR (ts = ? AND id < ?)) ORDER BY ts DESC, id DESC LIMIT ?", agent, cut.ts, cut.ts, cut.id, most)
	if err != nil {
		return nil, err
	}
	if ps.whole = len(starts) != most; ps.whole {
		ps.at = append(ps.at, partStart{})
	}
	for _, r := range slices.Backward(starts) {
		ps.at = append(ps.at, partStart{r.i("ts"), r.i("id")})
	}
	ps.end = len(ps.at)
	if before != nil {
		ps.at = append(ps.at, cut)
	}
	from := ps.at[0].ts
	ps.steps, ps.messages = make([]int, len(ps.at)), make([][]any, len(ps.at))
	where, args := chatLists(agent, c.viewer)
	listed, err := query(c.e.DB, "SELECT id, ts FROM requests WHERE ts >= ? AND ts <= ? AND "+where+" ORDER BY ts, id", append([]any{from, cut.ts}, args...)...)
	if err != nil {
		return nil, err
	}
	for _, r := range listed {
		part := ps.ofMessage(r.i("ts"), r.i("id"))
		ps.messages[part] = append(ps.messages[part], r.i("id"))
	}
	if ps.private != nil {
		return ps, nil
	}
	steps, err := query(c.e.DB, "SELECT at FROM transcript_events WHERE agent = ? AND at >= ? AND "+
		"(kind IN ('tool_use', 'thinking') OR (kind = 'text' AND item IS NOT NULL))", agent, from)
	if err != nil {
		return nil, err
	}
	for _, r := range steps {
		ps.steps[ps.of(r.i("at"))]++
	}
	return ps, nil
}

// of is the part of a line at second at: the newest one begun by then, so a line in the second a part begins is in it.
func (p *parts) of(at int64) int {
	return sort.Search(len(p.at), func(i int) bool { return p.at[i].ts > at }) - 1
}

// ofMessage is the part of message id at second at: the one it begins, else as any line.
func (p *parts) ofMessage(at, id int64) int {
	m := partStart{at, id}
	i := sort.Search(len(p.at), func(i int) bool { return !p.at[i].before(m) })
	if i < len(p.at) && p.at[i] == m {
		return i
	}
	return p.of(at)
}

// The ways take goes from a part.
const (
	older = -1
	newer = 1
)

// take is the last part of a page that goes from part i the way it is told: whole parts up to limit of them or until they hold steps steps,
// whichever comes first. A part with no message and no step uses none of the limit, so a page ends only where a line is left for the next.
// It is the part before i when none is taken.
func (p *parts) take(i, way, limit, steps int) int {
	last, taken, held := i-way, 0, 0
	for ; i >= 0 && i < p.end; i += way {
		if len(p.messages[i])+p.steps[i] > 0 {
			if taken == limit || held >= steps {
				break
			}
			taken++
		}
		held += p.steps[i]
		last = i
	}
	return last
}

// span is the seconds parts lo to hi hold items of, from from up to, not in, to.
func (p *parts) span(lo, hi int) (from, to int64) {
	if hi+1 < len(p.at) {
		return p.at[lo].ts, p.at[hi+1].ts
	}
	return p.at[lo].ts, math.MaxInt64
}

// cursor is a part as chat.page's before: the next page is the parts before it.
func (s partStart) cursor() string { return fmt.Sprintf("%d.%d", s.ts, s.id) }

// readPartCursor reads the before param: nil when absent.
func readPartCursor(params map[string]any) (*partStart, error) {
	v, has := params["before"]
	if !has || v == nil {
		return nil, nil
	}
	text, _ := v.(string)
	at, id, _ := strings.Cut(text, ".")
	s, err := strconv.ParseInt(at, 10, 64)
	n, err2 := strconv.ParseInt(id, 10, 64)
	if err != nil || err2 != nil {
		return nil, badParam("before is the before of a chat.page answer", "before")
	}
	return &partStart{s, n}, nil
}
