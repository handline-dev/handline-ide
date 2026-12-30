package workbundle

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/handline/handline/go/kit/gitrun"
)

// MirrorRepo is where a shared machine keeps the claim refs it mirrors from the main computer: one bare repository, whatever the
// workspaces the commits belong to, so a machine that becomes the main computer still holds them.
func MirrorRepo(home string) string { return filepath.Join(home, "work-mirror.git") }

var mirrorInit sync.Mutex

// EnsureMirror creates the bare repository if it does not exist.
func EnsureMirror(repo string) error {
	mirrorInit.Lock()
	defer mirrorInit.Unlock()
	if _, err := os.Stat(repo); err != nil {
		if out := gitrun.RunTimeout(os.TempDir(), Limit, "init", "--bare", "--quiet", repo); out.RC != 0 {
			return fmt.Errorf("git init: %s", strings.TrimSpace(out.Stderr))
		}
	}
	return nil
}

// Mirror makes the claim refs of the bare repository at repo equal want (ref to sha): a ref the main computer no longer lists is deleted,
// one that is missing or behind is fetched through ask, which returns the piece of the ref's bundle at an offset, less the commits listed
// in have. The first lists of one pass may be long: what is fetched is kept ref by ref, so a pass that fails goes on from there.
func Mirror(repo, scratch, refPrefix string, want map[string]string, ask func(ref string, have []string, offset int64) (Answer, error)) error {
	if err := EnsureMirror(repo); err != nil {
		return err
	}
	out := gitrun.RunTimeout(repo, Limit, "for-each-ref", "--format=%(objectname) %(refname)", refPrefix)
	if out.RC != 0 {
		return fmt.Errorf("git for-each-ref: %s", strings.TrimSpace(out.Stderr))
	}
	held := map[string]string{}
	var have []string
	for _, line := range strings.Split(strings.TrimSpace(out.Stdout), "\n") {
		if sha, ref, ok := strings.Cut(line, " "); ok {
			held[ref] = sha
			have = append(have, sha)
		}
	}
	for ref := range held {
		if _, listed := want[ref]; !listed {
			if out := gitrun.RunTimeout(repo, Limit, "update-ref", "-d", ref); out.RC != 0 {
				return fmt.Errorf("git update-ref -d %s: %s", ref, strings.TrimSpace(out.Stderr))
			}
		}
	}
	var failed []error
	for ref, sha := range want {
		if !strings.HasPrefix(ref, refPrefix) || !ObjectName(sha) {
			return fmt.Errorf("%q at %q is not a claim ref", ref, sha)
		}
		if held[ref] == sha {
			continue
		}
		rcv, got, err := Receive(scratch, "mirror "+ref, func(offset int64) (Answer, error) { return ask(ref, have, offset) })
		if err != nil { // one ref the main computer cannot serve does not hold the others back
			failed = append(failed, fmt.Errorf("%s: %w", ref, err))
			continue
		}
		err = rcv.Take(repo, ref, ref, got)
		rcv.Close()
		if err != nil {
			failed = append(failed, fmt.Errorf("%s: %w", ref, err))
			continue
		}
		have = append(have, got)
	}
	return errors.Join(failed...)
}
