package owners

import (
	"encoding/json"
	"maps"
	"sync"
)

// A device keeps the team's data only once an owner approved its Share. Every agent can write the database, so what was asked and
// answered is kept here, in the protected store: the main computer records it and tells the shared devices in each heartbeat, and they
// keep the same list, so whichever of them takes over knows it without trusting a row of the board it restores.

const (
	sharesNS   = "shares"
	sharesName = "approved"
)

// The states of a device's Share: it waits for an owner, one approved it, or one refused it.
const (
	ShareWaiting  = "waiting"
	ShareApproved = "approved"
	ShareRefused  = "refused"
)

// ShareRecord is one device's: whose device it was, its state, who put it there (the person asking, or the owner who answered) and
// when (Unix seconds). One made for another person's device says nothing of this one.
type ShareRecord struct {
	Person string `json:"person"`
	State  string `json:"state"`
	By     string `json:"by"`
	At     int64  `json:"at"`
}

var sharesMu sync.Mutex // the list is one entry, read and written whole

// Shares is every device's record, by node.
func Shares(k Reader) map[string]ShareRecord {
	out := map[string]ShareRecord{}
	if v, ok := k.Get(sharesNS, sharesName); ok {
		if json.Unmarshal([]byte(v), &out) != nil || out == nil {
			return map[string]ShareRecord{}
		}
	}
	return out
}

// ShareOf is node's record while it is person's device.
func ShareOf(k Reader, node, person string) (ShareRecord, bool) {
	r, ok := Shares(k)[node]
	if !ok || r.Person != person {
		return ShareRecord{}, false
	}
	return r, true
}

// Approved is whether node, person's device, has an owner's approval.
func Approved(k Reader, node, person string) bool {
	r, ok := ShareOf(k, node, person)
	return ok && r.State == ShareApproved
}

// KeepShare records r for node. An approval or an open ask already kept for that person in the same state stays, with its who and
// when; made is whether r was recorded.
func KeepShare(k Kept, node string, r ShareRecord) (made bool, err error) {
	sharesMu.Lock()
	defer sharesMu.Unlock()
	all := Shares(k)
	if had, ok := all[node]; ok && had.Person == r.Person && had.State == r.State && r.State != ShareRefused {
		return false, nil
	}
	all[node] = r
	return true, keepShares(k, all)
}

// EndShare drops node's record, as turning its Share off does; had is what was kept.
func EndShare(k Kept, node string) (had ShareRecord, err error) {
	sharesMu.Lock()
	defer sharesMu.Unlock()
	all := Shares(k)
	had, ok := all[node]
	if !ok {
		return had, nil
	}
	delete(all, node)
	return had, keepShares(k, all)
}

// ReplaceShares keeps all in place of every record kept: what the main computer's heartbeat answer told.
func ReplaceShares(k Kept, all map[string]ShareRecord) error {
	sharesMu.Lock()
	defer sharesMu.Unlock()
	if maps.Equal(Shares(k), all) {
		return nil
	}
	return keepShares(k, all)
}

func keepShares(k Kept, all map[string]ShareRecord) error {
	if len(all) == 0 {
		return k.Delete(sharesNS, sharesName)
	}
	b, err := json.Marshal(all)
	if err != nil {
		return err
	}
	return k.Put(sharesNS, sharesName, string(b))
}
