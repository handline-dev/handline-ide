package chatrelay

import (
	"encoding/json"
	"net"
	"sync"

	"github.com/handline/handline/go/agentctl/holder"
)

// queue is the records on their way to the reader, kept off the link's loop: a slow reader never holds the link up. Only a record past
// the last one given goes, so a record read again after the link came back is not given twice.
type queue struct {
	mu   sync.Mutex
	recs []holder.Record
	max  int64  // the last record's seq queued
	id   string // the holder instance read, once one said it
	wake chan struct{}
}

func (q *queue) push(rec holder.Record) {
	q.mu.Lock()
	if rec.Seq <= q.max && rec.Holder != "gap" {
		q.mu.Unlock()
		return
	}
	q.max = max(q.max, rec.Seq)
	q.recs = append(q.recs, rec)
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

// is takes instance as the one read when none was said yet, and reports whether it is that one; "" says nothing.
func (q *queue) is(instance string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.id == "" {
		q.id = instance
	}
	return instance == "" || instance == q.id
}

// last is the last record queued, or from when none was.
func (q *queue) last(from int64) int64 {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.max == 0 {
		q.max = from
	}
	return q.max
}

func (q *queue) drain(c net.Conn, done <-chan struct{}) {
	for {
		select {
		case <-q.wake:
		case <-done:
			return
		}
		q.mu.Lock()
		out := q.recs
		q.recs = nil
		q.mu.Unlock()
		for _, rec := range out {
			b, _ := json.Marshal(rec)
			if _, err := c.Write(append(b, '\n')); err != nil {
				return
			}
		}
	}
}
