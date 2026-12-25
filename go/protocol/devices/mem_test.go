package devices

import (
	"sort"
	"strings"
	"sync"
)

// MemStore keeps devices in memory, for tests of what does not need the database.
type MemStore struct {
	mu     sync.Mutex
	byID   map[string]Device
	byHash map[string]string
}

func NewMemStore() *MemStore {
	return &MemStore{byID: map[string]Device{}, byHash: map[string]string{}}
}

func (s *MemStore) Add(d Device, tokenHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.byID[d.ID], s.byHash[tokenHash] = d, d.ID
	return nil
}

// AddReplacing is db.DeviceStore.AddReplacing in memory, in one hold of the lock: replaces goes when it is the same person's device and no
// machine's.
func (s *MemStore) AddReplacing(d Device, tokenHash, replaces string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	old, had := s.byID[replaces]
	s.byID[d.ID], s.byHash[tokenHash] = d, d.ID
	if !had || replaces == d.ID || old.Person != d.Person || old.Node != "" {
		return false, nil
	}
	delete(s.byID, replaces)
	for h, i := range s.byHash {
		if i == replaces {
			delete(s.byHash, h)
		}
	}
	return true, nil
}

// Rejoin is db.DeviceStore.Rejoin in memory: the same person's device with d.Node, else d.Machine.
func (s *MemStore) Rejoin(d Device, tokenHash, self string) (Device, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, old := range s.byID {
		if d.RecoverDevice != "" {
			if old.ID != d.RecoverDevice || old.Node != d.Node || old.LastSeen != nil || old.EncPub != d.EncPub {
				continue
			}
		} else if d.AccountDevice != "" && old.AccountDevice != d.AccountDevice {
			continue
		}
		if old.Node != "" && old.Node != self && old.Person == d.Person && (old.Node == d.Node || d.Machine != "" && old.Machine == d.Machine) {
			for h, i := range s.byHash {
				if i == old.ID {
					delete(s.byHash, h)
				}
			}
			old.Kind, old.Address, old.On = d.Kind, d.Address, true
			if d.AccountDevice != "" {
				old.AccountDevice, old.EncPub = d.AccountDevice, d.EncPub
			}
			s.byID[old.ID], s.byHash[tokenHash] = old, old.ID
			return old, true, nil
		}
	}
	return Device{}, false, nil
}

func (s *MemStore) ByTokenHash(hash string) (Device, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	id, ok := s.byHash[hash]
	return s.byID[id], ok, nil
}

func (s *MemStore) Delete(id string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.byID[id]; !ok {
		return false, nil
	}
	delete(s.byID, id)
	for h, i := range s.byHash {
		if i == id {
			delete(s.byHash, h)
		}
	}
	return true, nil
}

func (*MemStore) Removal(string, int64) (string, int64, error) { return "", 0, nil }

func (*MemStore) RecordRemoval(string, string, string, string, int64) error { return nil }

func (s *MemStore) List() ([]Device, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Device, 0, len(s.byID))
	for _, d := range s.byID {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Created < out[j].Created || out[i].Created == out[j].Created && out[i].ID < out[j].ID
	})
	return out, nil
}

// change edits the device id names, and says whether there is one.
func (s *MemStore) change(id string, edit func(*Device)) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if ok {
		edit(&d)
		s.byID[id] = d
	}
	return ok
}

func (s *MemStore) Touch(id string, ts int64) error {
	s.change(id, func(d *Device) { d.LastSeen = &ts })
	return nil
}

func (s *MemStore) SetClient(id, client string) error {
	s.change(id, func(d *Device) { d.Client = client })
	return nil
}

// SetNode keeps only the switch: a MemStore has no node rows to hold a memory cap.
func (s *MemStore) SetNode(id, person string, n NodeSet) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d, ok := s.byID[id]
	if ok = ok && d.Node != "" && d.Person == person; ok && n.On != nil {
		d.On = *n.On
		s.byID[id] = d
	}
	return ok, nil
}

func (s *MemStore) Rename(id, name string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.byID {
		if d.ID != id && strings.EqualFold(d.Name, name) {
			return false, ErrNameTaken
		}
	}
	d, ok := s.byID[id]
	if ok {
		d.Name = name
		s.byID[id] = d
	}
	return ok, nil
}

func (s *MemStore) SetPush(id string, p Push) (bool, error) {
	return s.change(id, func(d *Device) { d.Push = &p }), nil
}

func (s *MemStore) SetEncPub(id, encPub string) error {
	s.change(id, func(d *Device) { d.EncPub = encPub })
	return nil
}

func (s *MemStore) SetNotices(id string, n Notices) (bool, error) {
	return s.change(id, func(d *Device) { n.ToldUntil = d.Notices.ToldUntil; d.Notices = n }), nil
}

func (s *MemStore) SetToldUntil(id string, until int64) error {
	s.change(id, func(d *Device) { d.Notices.ToldUntil = max(d.Notices.ToldUntil, until) })
	return nil
}

func (s *MemStore) DropPush(id, token string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.byID[id]; ok && d.Push != nil && d.Push.Token == token {
		d.Push = nil
		s.byID[id] = d
	}
	return nil
}
