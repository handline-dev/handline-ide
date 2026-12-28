package relay

import (
	"sync"
	"time"
)

// A device on the relay may ask any other for its key, or send a hello it cannot answer, and each is answered with a frame of up to
// 1.2 KB written off the read loop. Each peer is held to a burst and a steady rate of such answers, and the answers in flight to all
// peers are capped, so a peer that asks in a loop costs this device a bounded share of its work and memory; an ask dropped is asked
// again by the dial that made it.
const (
	replyBurst    = 8
	replyEvery    = time.Second // the steady rate: one answer a peer a second once its burst is spent
	repliesInFlow = 32
	repliesKept   = 256 // peers remembered; past it, those idle for a minute are forgotten
)

type replyBudget struct {
	mu     sync.Mutex
	peers  map[string]replyBucket
	flying int
}

type replyBucket struct {
	tokens float64
	at     time.Time
}

// full is whether no more peers can be kept, once those idle for a minute are dropped.
func (b *replyBudget) full(now time.Time) bool {
	if len(b.peers) < repliesKept {
		return false
	}
	for p, old := range b.peers {
		if now.Sub(old.at) > time.Minute {
			delete(b.peers, p)
		}
	}
	return len(b.peers) >= repliesKept
}

// take is whether peer may be answered now; when it may, the caller sends the answer and calls done once it is sent.
func (b *replyBudget) take(peer string, now time.Time) (done func(), ok bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.flying >= repliesInFlow {
		return nil, false
	}
	if b.peers == nil {
		b.peers = map[string]replyBucket{}
	}
	bucket, known := b.peers[peer]
	if !known {
		if b.full(now) {
			return nil, false
		}
		bucket = replyBucket{tokens: replyBurst, at: now}
	}
	bucket.tokens = min(replyBurst, bucket.tokens+float64(now.Sub(bucket.at))/float64(replyEvery))
	bucket.at = now
	if bucket.tokens < 1 {
		b.peers[peer] = bucket
		return nil, false
	}
	bucket.tokens--
	b.peers[peer] = bucket
	b.flying++
	return func() {
		b.mu.Lock()
		b.flying--
		b.mu.Unlock()
	}, true
}

// answer writes msg to from off the read loop, which must not wait on a write, unless from has had its share of answers.
func (e *Endpoint) answer(from string, msg func() []byte) {
	done, ok := e.replies.take(from, time.Now())
	if !ok {
		return
	}
	go func() {
		defer done()
		_ = e.write(from, msg())
	}()
}
