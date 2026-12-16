// Package protected is the protected store: what only the founder may say, kept where no agent can write it.
// It lives outside the handline home, under ~/.config/handline/protected, which an agent's sandbox does not list as writable; reading is
// open, but for the folders of keys, tokens and secrets (sessiontoken HiddenFolders). It holds decisions and the founder's secrets for
// agents' sessions; no account credential belongs here.
// Put and Delete also refuse when $HANDLINE_AGENT names an agent, so where the sandbox is off the answer is still no from here:
// a convenience, not the lock; the lock is the location. The iPhone app's stores are entries of the system's own keeper (Keep).
package protected

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/handline/handline/go/kit/paths"
)

var (
	plain    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)
	nonAlnum = regexp.MustCompile(`[^A-Za-z0-9]`)
)

// ErrNotTheFounder is what a write from an agent's session gets.
var ErrNotTheFounder = errors.New("this is the owner's to set, from a terminal or the screen, not an agent's")

// Human is the founder's own name as a caller: not an agent.
const Human = "human"

// Store is the protected store kept for one home.
type Store struct {
	Root string
	kept Keeper // nil: files under Root
}

// Keeper keeps entries somewhere other than files: the iOS Keychain. root is the store's home name, as New was given it.
type Keeper interface {
	// Get is the entry, "" for none; an error when it cannot be read.
	Get(root, namespace, name string) (string, error)
	Put(root, namespace, name, value string) error
	// Delete removes the entry; none is no error.
	Delete(root, namespace, name string) error
}

var keeper Keeper

// Keep has every store New makes from here on keep its entries in k, under the home's name as it is given. It is called once, before
// any store is made.
func Keep(k Keeper) { keeper = k }

// RootFor is the store kept for home: ~/.config/handline/protected/<the resolved home with every other character a dash>.
func RootFor(home string) string { return RootUnder(paths.UserHome(), home) }

// RootUnder is RootFor for a process whose user home is userHome (HANDLINE_TEST_ROOT).
func RootUnder(userHome, home string) string {
	if real, err := filepath.EvalSymlinks(home); err == nil {
		home = real
	}
	if abs, err := filepath.Abs(home); err == nil {
		home = abs
	}
	return filepath.Join(userHome, ".config", "handline", "protected", nonAlnum.ReplaceAllString(home, "-"))
}

// New is the store for home.
func New(home string) *Store {
	if keeper != nil {
		return &Store{Root: home, kept: keeper}
	}
	return &Store{Root: RootFor(home)}
}

func (s *Store) entry(namespace, name string) (string, error) {
	for _, part := range []string{namespace, name} {
		if !plain.MatchString(part) {
			return "", fmt.Errorf("not a plain name: %q", part)
		}
	}
	return filepath.Join(s.Root, namespace, name), nil
}

// Get is the entry; ok is false when there is none, or when the store cannot be read at all, which is what an agent's
// sandbox says. For a decision or a grant that is the answer that grants nothing.
func (s *Store) Get(namespace, name string) (string, bool) {
	p, err := s.entry(namespace, name)
	if err != nil {
		return "", false
	}
	if s.kept != nil {
		v, err := s.kept.Get(s.Root, namespace, name)
		return v, err == nil && v != ""
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return "", false
	}
	return string(b), true
}

// IsOff is whether the founder recorded off. A store that cannot be read or holds no entry is not off: a gate that reads it
// stays on, so a sandbox can never switch one off by hiding the store.
func (s *Store) IsOff(namespace, name string) bool {
	v, ok := s.Get(namespace, name)
	return ok && v == "off"
}

// InAgentSession is whether $HANDLINE_AGENT names an agent: anyone but the founder's own human.
func InAgentSession() bool {
	v, _ := paths.Getenv("AGENT")
	return v != "" && v != Human
}

func founderOnly() error {
	if InAgentSession() {
		return ErrNotTheFounder
	}
	return nil
}

// Ensure makes the namespace's folder, private (0700, with the store's root) when this creates it.
func (s *Store) Ensure(namespace string) error {
	if err := founderOnly(); err != nil {
		return err
	}
	if s.kept != nil {
		return nil // it has no folders
	}
	folder := filepath.Join(s.Root, namespace)
	if _, err := os.Stat(folder); err == nil {
		return nil
	}
	if err := os.MkdirAll(folder, 0o755); err != nil {
		return err
	}
	for _, d := range []string{s.Root, folder} {
		if err := os.Chmod(d, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// Put records value.
func (s *Store) Put(namespace, name, value string) error {
	if err := founderOnly(); err != nil {
		return err
	}
	p, err := s.entry(namespace, name)
	if err != nil {
		return err
	}
	if s.kept != nil {
		return s.kept.Put(s.Root, namespace, name, value)
	}
	if err := s.Ensure(namespace); err != nil {
		return err
	}
	f, err := os.CreateTemp(filepath.Dir(p), ".put-")
	if err != nil {
		return err
	}
	tmp := f.Name()
	_, werr := f.WriteString(value)
	cerr := f.Close()
	if werr != nil || cerr != nil {
		os.Remove(tmp)
		return errors.Join(werr, cerr)
	}
	if err := os.Rename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Delete removes the entry; none is no error.
func (s *Store) Delete(namespace, name string) error {
	if err := founderOnly(); err != nil {
		return err
	}
	p, err := s.entry(namespace, name)
	if err != nil {
		return err
	}
	if s.kept != nil {
		return s.kept.Delete(s.Root, namespace, name)
	}
	if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// Exposure is what makes this store no lock at all, for hl doctor: it sits inside a folder the agents write, or something
// other than its owner can write to it.
func (s *Store) Exposure(home string) []string {
	var out []string
	here, err := filepath.EvalSymlinks(s.Root)
	if err != nil {
		here = s.Root
	}
	liveHome, err := filepath.EvalSymlinks(home)
	if err != nil {
		liveHome = home
	}
	if here == liveHome || strings.HasPrefix(here, liveHome+string(filepath.Separator)) {
		out = append(out, fmt.Sprintf("%s is inside %s, which every agent can write", here, liveHome))
	}
	node := here
	for {
		if _, err := os.Stat(node); err == nil || filepath.Dir(node) == node {
			break
		}
		node = filepath.Dir(node)
	}
	if st, err := os.Stat(node); err == nil && st.Mode().Perm()&0o022 != 0 {
		out = append(out, fmt.Sprintf("%s can be written by its group or others", node))
	}
	return out
}
