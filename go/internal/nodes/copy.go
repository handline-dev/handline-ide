package nodes

import (
	"encoding/json"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// CopyChunk bounds the data one node.copy.pull answer carries, base64 in JSON well under the link's frame (rpc.MaxLineBytes).
const CopyChunk = 512 << 10

// Copy is the board's copy as the master serves it to its owner's runners (boardcopy): the folder Litestream writes, and when each
// runner's mirror last held all of it.
type Copy struct {
	Dir string
	// Stores are the people whose store the master copies, and StoreDir the folder of each copy (boardcopy.Stores.Held and StoreDir); nil copies none.
	Stores   func() []string
	StoreDir func(person string) string

	mu      sync.Mutex
	matched map[string]time.Time
	upto    map[string]uint64 // the last transaction each runner's mirror said it holds (boardcopy.At)
	waits   []chan struct{}   // closed at the next pull
	holding map[string]int    // the WaitHolds under way for each runner
}

func (c *Copy) set(node string, at *time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.matched == nil {
		c.matched = map[string]time.Time{}
	}
	if at == nil {
		delete(c.matched, node)
	} else {
		c.matched[node] = *at
	}
}

// pulled keeps how far node's mirror is, as its pull said: the last transaction it holds; it answers which change files its pull
// brings.
func (c *Copy) pulled(node string, upto uint64) boardcopy.Follow {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.upto == nil {
		c.upto = map[string]uint64{}
	}
	c.upto[node] = upto
	for _, w := range c.waits {
		close(w)
	}
	c.waits = nil
	if c.holding[node] > 0 {
		return boardcopy.EachTransaction
	}
	return boardcopy.ByMinute
}

// WaitHolds waits until node's mirror holds the copy up to transaction txid (boardcopy.Copier.Synced); false when stop is done first.
// While it waits, node's pulls bring each transaction, not only the minute files.
func (c *Copy) WaitHolds(node string, txid uint64, stop <-chan struct{}) bool {
	c.mu.Lock()
	if c.holding == nil {
		c.holding = map[string]int{}
	}
	c.holding[node]++
	c.mu.Unlock()
	defer func() {
		c.mu.Lock()
		if c.holding[node]--; c.holding[node] == 0 {
			delete(c.holding, node)
		}
		c.mu.Unlock()
	}()
	for {
		c.mu.Lock()
		if c.upto[node] >= txid {
			c.mu.Unlock()
			return true
		}
		w := make(chan struct{})
		c.waits = append(c.waits, w)
		c.mu.Unlock()
		select {
		case <-w:
		case <-stop:
			return false
		}
	}
}

// CopyOf is node.status's copy of node: when its mirror last held all a pull sends it (the copy by the minute) and how many seconds
// ago that was; nil when the master keeps no copy or node holds none (another person's runner, or one that has not caught up yet).
func (r *Registry) CopyOf(node string) any {
	if r.Copy == nil {
		return nil
	}
	r.Copy.mu.Lock()
	defer r.Copy.mu.Unlock()
	at, ok := r.Copy.matched[node]
	if !ok {
		return nil
	}
	return map[string]any{"matched_at": at.UTC().Format("2006-01-02T15:04:05Z"), "behind_s": int64(time.Since(at).Seconds())}
}

// mayHoldStore is whether node may keep a copy of person's store: a shared machine (or an owner's) keeps every person's, unless its
// copy is off; a personal machine keeps its own person's and no other's.
func (r *Registry) mayHoldStore(node, person string) (bool, error) {
	holds, err := r.holdsBoard(node)
	if err != nil {
		return false, err
	}
	if holds {
		return r.keepsCopy(node)
	}
	_, _, id, err := db.NodeShare(r.DB, node)
	return err == nil && id.Valid && actor.Key(actor.Person, id.Int64) == person, err
}

// copyStores is node.copy.stores: the people whose store the calling runner may keep a copy of and the master holds one of.
func (r *Registry) copyStores(c *rpc.Conn, _ map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.copy.stores is a runner's own call, on its link", "node", "")
	}
	people := []string{}
	if r.Copy != nil && r.Copy.Stores != nil {
		for _, person := range r.Copy.Stores() {
			if ok, err := r.mayHoldStore(node, person); err != nil {
				return nil, err
			} else if ok {
				people = append(people, person)
			}
		}
	}
	sort.Strings(people)
	return map[string]any{"stores": people}, nil
}

// copyGate is the folder of the copy a pull of person's store (the board's when person is "") is served from, and the key its progress is
// kept under; refused when node may keep none. A board pull of a machine that may not drops its progress.
func (r *Registry) copyGate(node, person string) (dir, key string, err error) {
	if person != "" { // a person's store: a shared machine's, or the copy of the person's own machine
		if ok, err := r.mayHoldStore(node, person); err != nil {
			return "", "", err
		} else if !ok {
			return "", "", rpc.Refused("this runner keeps no copy of that person's store", "owner", "")
		}
		if r.Copy.StoreDir == nil || r.Copy.Stores == nil || !slices.Contains(r.Copy.Stores(), person) {
			return "", "", rpc.Refused("this main computer keeps no copy of that store now", "copy", "")
		}
		return r.Copy.StoreDir(person), node + "|" + person, nil
	}
	holds, err := r.holdsBoard(node)
	if err != nil {
		return "", "", err
	}
	if !holds {
		r.Copy.set(node, nil)
		return "", "", rpc.Refused("only a shared machine keeps a copy of the board", "owner", "")
	}
	if on, err := r.keepsCopy(node); err != nil {
		return "", "", err
	} else if !on {
		r.Copy.set(node, nil)
		return "", "", rpc.Refused("the owner turned off the board's copy here", "off", "")
	}
	return r.Copy.Dir, node, nil
}

// copyPull is node.copy.pull: what the calling runner's mirror lacks of the board's copy, in pieces. Only a shared machine's runner
// holds one (gate owner), whoever owns it; a personal machine of another person drops its copy when told so.
func (r *Registry) copyPull(c *rpc.Conn, p map[string]any) (any, error) {
	node := r.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.copy.pull is a runner's own call, on its link", "node", "")
	}
	if r.Copy == nil {
		return nil, rpc.Refused("this main computer keeps no copy of its board now", "copy", "")
	}
	person, _ := p["store"].(string)
	dir, key, err := r.copyGate(node, person)
	if err != nil {
		return nil, err
	}
	if c.Door == rpc.RelayDoor { // every byte over the relay is counted: the copy waits for a direct link
		return nil, rpc.Refused("the board's copy is not sent over the relay", "relay", "")
	}
	if b, _, _ := r.Heard(node); b.Metered { // phone data is counted too: the copy waits for a link that is not
		return nil, rpc.Refused("the board's copy is not sent over phone data", "cellular", "")
	}
	var at boardcopy.At
	b, err := json.Marshal(p)
	if err != nil || json.Unmarshal(b, &at) != nil {
		return nil, rpc.BadRequestError("snapshot and parts are {path, size}, upto a transaction number", "upto", rpc.InvalidParams)
	}
	follow := r.Copy.pulled(key, at.Upto)
	ans, err := boardcopy.Changes(dir, at, CopyChunk, follow)
	if err != nil {
		return nil, err
	}
	if ans.Current { // it already holds all of the copy: only this says so for certain
		now := time.Now()
		r.Copy.set(key, &now)
	}
	return ans, nil
}
