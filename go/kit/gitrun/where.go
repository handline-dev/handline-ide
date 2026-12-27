package gitrun

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"time"
)

// Machine is the machine a folder is on, as this package reaches it: git there, and whether a path there is a folder.
type Machine interface {
	Git
	// Lines is Lines read there, in at most limit.
	Lines(dir, commit, path string, from, to int, limit time.Duration) (LinesResult, error)
	// IsDir is whether p is a folder there; an error when the machine did not answer.
	IsDir(p string) (bool, error)
}

// Where is the machine dir is on: nil for this one, or why the one it is on cannot be reached now ("MacBook Air is offline").
type Where func(dir string) (Machine, error)

var where atomic.Pointer[Where]

// Place sends every git run and folder check of this package to the machine its folder is on, as w says (the master, whose projects
// may be on its runners), so no caller needs to know where a folder is. The func it returns stops that, unless another Place came since.
func Place(w Where) (unplace func()) {
	p := &w
	where.Store(p)
	return func() { where.CompareAndSwap(p, nil) }
}

// On is the machine dir is on: nil for this one, or why the one it is on cannot be reached now.
func On(dir string) (Machine, error) {
	w := where.Load()
	if w == nil || dir == "" {
		return nil, nil
	}
	return (*w)(dir)
}

// placed runs git on the machine its folder is on, as Run does.
type placed struct{}

func (placed) Git(dir string, limit time.Duration, args ...string) Result {
	return RunTimeout(dir, limit, args...)
}

// Reach is why dir's machine cannot be reached now, nil when it can or dir is on this one.
func Reach(dir string) error {
	_, err := On(dir)
	return err
}

// Elsewhere is whether dir is on another machine than this one, reached or not.
func Elsewhere(dir string) bool {
	m, err := On(dir)
	return m != nil || err != nil
}

// IsDir is whether p is a folder on the machine it is on; false when that machine cannot be reached.
func IsDir(p string) bool {
	m, err := On(p)
	if err != nil {
		return false
	}
	if m == nil {
		m = Local{}
	}
	ok, err := m.IsDir(p)
	return err == nil && ok
}

func (Local) IsDir(p string) (bool, error) {
	st, err := os.Stat(p)
	return err == nil && st.IsDir(), nil
}

// PatchID is `git patch-id` of a diff, run here: it reads no repository, so a diff read on another machine is counted here too.
func PatchID(diff string, flags ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := Command(ctx, append([]string{"patch-id"}, flags...)...)
	cmd.Dir, cmd.Stdin = os.TempDir(), strings.NewReader(diff)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git patch-id: %w %s", err, strings.TrimSpace(errb.String()))
	}
	return out.String(), nil
}
