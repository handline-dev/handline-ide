// Package fileontest is another machine for tests: its folders are under /away, held in a folder here, and git runs, folder checks
// and file calls there go as a runner's do, the file calls through their wire form (JSON) and fileon.Serve.
package fileontest

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/kit/gitrun"
)

const (
	// Root is the folder the other machine's folders are under.
	Root = "/away"
	// Off is the folder of a machine that is offline.
	Off = "/off"
	// Offline is what a call to Off's machine says.
	Offline = "MacBook Air is offline"
)

// Away is the other machine; Files counts the file calls it was sent, and Silent makes them get no answer, as over a link gone quiet.
type Away struct {
	dir    string
	Files  atomic.Int64
	Silent atomic.Bool
}

// Place makes the folders under Root the other machine's, held in dir, and those under Off an offline machine's, until the test ends.
// The test runs alone (no t.Parallel): the place is the process's.
func Place(t testing.TB, dir string) *Away {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	a := &Away{dir: real}
	unplace := gitrun.Place(func(p string) (gitrun.Machine, error) {
		switch {
		case p == Root || strings.HasPrefix(p, Root+"/"):
			return a, nil
		case p == Off || strings.HasPrefix(p, Off+"/"):
			return nil, errors.New(Offline)
		}
		return nil, nil
	})
	t.Cleanup(unplace)
	return a
}

func (a *Away) here(p string) string { return a.dir + strings.TrimPrefix(p, Root) }

func (a *Away) Git(dir string, limit time.Duration, args ...string) gitrun.Result {
	return gitrun.Local{}.Git(a.here(dir), limit, args...)
}

func (a *Away) IsDir(p string) (bool, error) { return gitrun.Local{}.IsDir(a.here(p)) }

func (a *Away) File(p map[string]any) (map[string]any, error) {
	a.Files.Add(1)
	if a.Silent.Load() {
		return nil, errors.New("runner.file: no answer in 1m0s")
	}
	var q map[string]any
	if err := wire(p, &q); err != nil {
		return nil, err
	}
	dir, _ := q["dir"].(string)
	q["dir"] = a.here(dir)
	res, err := fileon.Serve(q)
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := wire(res, &out); err != nil {
		return nil, err
	}
	if s, ok := out["path"].(string); ok && strings.HasPrefix(s, a.dir) {
		out["path"] = Root + strings.TrimPrefix(s, a.dir)
	}
	return out, nil
}

func wire(v, into any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, into)
}

func (a *Away) Lines(dir, commit, path string, from, to int, limit time.Duration) (gitrun.LinesResult, error) {
	return gitrun.Local{}.Lines(a.here(dir), commit, path, from, to, limit)
}
