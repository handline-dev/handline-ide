package boardcopy

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/atomicfile"
)

// StoreDir is where a home keeps the copy of person's own store: inside that person's folder, so the deny-read list that keeps
// another person's agents out of the folder covers it, on the master (the replica) and on a runner (the mirror) alike.
func StoreDir(home, person string) string { return filepath.Join(home, "people", person, "store-copy") }

const markEvery = 10 * time.Second

// matchedFile is where a machine's mirror of person's store says when it last held all the master sent it: beside the copy, in the
// person's folder, so what removes the copy removes it too.
func matchedFile(home, person string) string {
	return filepath.Join(home, "people", person, "store-copy.matched")
}

// MarkMatched records that the mirror of person's store under home held all a pull sent it at at, which is the age of what a read of
// that copy answers. A mark under markEvery old is left as it is, so a copy that is level is not written to every second.
func MarkMatched(home, person string, at time.Time) error {
	if was, ok := MatchedAt(home, person); ok && at.Sub(was) < markEvery {
		return nil
	}
	return atomicfile.Write(matchedFile(home, person), strconv.FormatInt(at.Unix(), 10))
}

// MatchedAt is when the mirror of person's store under home last held all a pull sent it; false when it never did.
func MatchedAt(home, person string) (time.Time, bool) {
	b, err := os.ReadFile(matchedFile(home, person))
	if err != nil {
		return time.Time{}, false
	}
	n, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	return time.Unix(n, 0), err == nil
}

// ForgetMatched drops the record of MarkMatched, with the copy it described.
func ForgetMatched(home, person string) error {
	if err := os.Remove(matchedFile(home, person)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// storeIDFile holds the id of the store file beside it, made with the first copy: a store made anew has another, so the copy of
// the old one is cleared (Start) and not carried on.
const storeIDFile = "store.copy-id"

// storeID is the id of person's store under home, made on first use.
func storeID(home, person string) (string, error) {
	path := filepath.Join(home, "people", person, storeIDFile)
	if b, err := os.ReadFile(path); err == nil && strings.TrimSpace(string(b)) != "" {
		return strings.TrimSpace(string(b)), nil
	} else if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	id := hex.EncodeToString(raw)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", err
	}
	return id, atomicfile.Write(path, id)
}

// Stores are the copies of the person stores a master holds, one Copier each, started as a store is attached.
type Stores struct {
	mu      sync.Mutex
	copiers map[string]*Copier
	failed  map[string]bool // a person whose copy did not start, said once
	stopped bool
}

// Sync starts the copy of each person's store (the file at path(person) under home) that has none yet. log says what did not start.
func (s *Stores) Sync(home string, people []string, path func(person string) string, log func(format string, args ...any)) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped {
		return
	}
	if s.copiers == nil {
		s.copiers, s.failed = map[string]*Copier{}, map[string]bool{}
	}
	for _, person := range people {
		if s.copiers[person] != nil {
			continue
		}
		c, err := startStore(home, person, path(person))
		if err != nil {
			if !s.failed[person] {
				s.failed[person] = true
				log("the copy of the store of %s did not start, so no other machine keeps one: %v", person, err)
			}
			continue
		}
		delete(s.failed, person)
		s.copiers[person] = c
	}
}

func startStore(home, person, path string) (*Copier, error) {
	id, err := storeID(home, person)
	if err != nil {
		return nil, err
	}
	return Start(path, StoreDir(home, person), id)
}

// Held is the people whose store this master copies.
func (s *Stores) Held() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var people []string
	for p := range s.copiers {
		people = append(people, p)
	}
	return people
}

// Stop stops every copy, after the connections of the stores have closed; a Sync after it starts none.
func (s *Stores) Stop() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
	var first error
	for p, c := range s.copiers {
		if err := c.Stop(); err != nil && first == nil {
			first = err
		}
		delete(s.copiers, p)
	}
	return first
}
