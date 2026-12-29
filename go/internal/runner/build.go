package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent/claudecode/turns"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/atomicfile"
)

// BuildNames are the files of a build a master hands its runners: the daemon and the hl beside it.
var BuildNames = []string{"handlined", "hl"}

// BuildFile is one file of a build: its name, size and sha256.
type BuildFile struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	Sum  string `json:"sum"`
}

// BuildOffer is the master's build a heartbeat's answer names to a runner it wants on it: its version and files. Now is set when a
// person's Update asked for it: it is taken while a turn runs here or the app here does not allow an update by itself.
type BuildOffer struct {
	Version string      `json:"version"`
	Files   []BuildFile `json:"files"`
	Now     bool        `json:"now,omitempty"`
}

// Platform is this build's GOOS/GOARCH: a master's build runs only on a runner of the same.
func Platform() string { return runtime.GOOS + "/" + runtime.GOARCH }

// BuildDir is where a runner keeps the master's build it took: one, the newest, replaced in place so the hl its hooks call stays.
func BuildDir(home string) string { return filepath.Join(home, "build") }

// buildVersion is the file in BuildDir naming the version kept there, written once its files are.
const buildVersion = "version"

// KeptBuild is the handlined of the build this home keeps for master version v, "" when it keeps none of v.
func KeptBuild(home, v string) string {
	b, err := os.ReadFile(filepath.Join(BuildDir(home), buildVersion))
	if err != nil || v == "" || strings.TrimSpace(string(b)) != v {
		return ""
	}
	return filepath.Join(BuildDir(home), "handlined")
}

// Again is closed once this runner took the master's build: main stops it and starts again on AgainExe.
func (r *Runner) Again() <-chan struct{} { return r.again }

// AgainExe is the handlined to start again on once Again is closed.
func (r *Runner) AgainExe() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.againExe
}

// takeBuild fetches the build o names over the link, checks each file's size and sha256, keeps it in BuildDir and has main start again
// on it, once no agent turn runs here and the app here allows it unless o is Now: an offer meanwhile is left for a later heartbeat's answer. One at a time; a
// build refused is not fetched again until this daemon starts again, and its reason goes up in each heartbeat.
func (r *Runner) takeBuild(o BuildOffer) {
	if o.Version == r.cfg.Sha || (!o.Now && r.heldByItself()) || !r.fetching.CompareAndSwap(false, true) {
		return
	}
	r.mu.Lock()
	refused := r.refusedBuild[o.Version] != ""
	r.mu.Unlock()
	if refused {
		r.fetching.Store(false)
		return
	}
	r.wg.Add(1)
	go func() {
		defer r.wg.Done()
		if err := r.keepBuild(o); err != nil {
			var bad *badBuild
			if !errors.As(err, &bad) && !r.wrongAgain(o.Version, err) { // the link ended, or the disk: the next heartbeat's answer tries again
				r.cfg.Log("runner: the main computer's build %s did not arrive: %v", o.Version, err)
				r.fetching.Store(false)
				return
			}
			r.cfg.Log("runner: the main computer's build %s was refused: %v", o.Version, err)
			r.mu.Lock()
			r.refusedBuild[o.Version] = err.Error()
			r.mu.Unlock()
			r.fetching.Store(false)
			r.beatSoon()
			return
		}
		if !o.Now && r.heldByItself() { // held since it came: a later heartbeat's answer starts again on it
			r.fetching.Store(false)
			return
		}
		r.mu.Lock()
		r.againExe = KeptBuild(r.cfg.Home, o.Version)
		r.mu.Unlock()
		r.cfg.Log("runner: took the main computer's build %s: starting again on it", o.Version)
		r.againOnce.Do(func() { close(r.again) })
	}()
}

// errKeptWrong is a file that does not check after it was gone on with from what was kept.
var errKeptWrong = errors.New("what was kept of it does not check")

// wrongAgain is whether err is v's kept part not checking for the second time: over a link that always drops, every fetch goes on from
// a kept part, so a build that never checks would be fetched for ever.
func (r *Runner) wrongAgain(v string, err error) bool {
	if !errors.Is(err, errKeptWrong) {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	again := r.keptWrong == v
	r.keptWrong = v
	return again
}

// keepBuild has o's build in BuildDir: fetched, unless it is kept there already.
func (r *Runner) keepBuild(o BuildOffer) error {
	if KeptBuild(r.cfg.Home, o.Version) != "" {
		return nil
	}
	r.cfg.Log("runner: the main computer runs Handline %s: taking its build", o.Version)
	return fetchBuild(r.cfg.Home, o, r.readPiece)
}

// heldByItself is whether nothing may update here by itself now: a turn runs, or the app here does not allow it.
func (r *Runner) heldByItself() bool { return r.turnRuns() || !appOf(r.cfg.Home).MayInstall() }

// turnRuns is whether an agent turn runs in a session here, as its hooks last said.
func (r *Runner) turnRuns() bool {
	r.mu.Lock()
	agents := make([]string, 0, len(r.sessions))
	for a := range r.sessions {
		agents = append(agents, a)
	}
	r.mu.Unlock()
	return slices.ContainsFunc(agents, func(a string) bool { return r.turns.State(a) == turns.Working })
}

// badBuild is a build that came whole but is not what the master named: refused until this daemon starts again.
type badBuild struct{ why string }

func (b *badBuild) Error() string { return b.why }

// fetchBuild reads o's files with read into a folder beside home's BuildDir, checks them, and renames each into BuildDir, its version
// file last. What arrived stays in that folder when the fetch is cut short, so the next one goes on from there: over a link that keeps
// dropping, one that starts over never ends.
func fetchBuild(home string, o BuildOffer, read func(name string, off int64) ([]byte, error)) (err error) {
	names, parts := map[string]bool{}, map[string]bool{}
	for _, f := range o.Files {
		if !slices.Contains(BuildNames, f.Name) || names[f.Name] {
			return &badBuild{fmt.Sprintf("the main computer's build names the file %q", f.Name)}
		}
		if b, err := hex.DecodeString(f.Sum); err != nil || len(b) != sha256.Size {
			return &badBuild{fmt.Sprintf("the main computer's build names no sha256 for %s", f.Name)}
		}
		names[f.Name], parts[partName(f)] = true, true
	}
	if len(names) != len(BuildNames) {
		return &badBuild{"the main computer's build lacks a file of " + strings.Join(BuildNames, " and ")}
	}
	dir := BuildDir(home)
	tmp := dir + ".part"
	defer func() {
		var bad *badBuild
		if err == nil || errors.As(err, &bad) {
			os.RemoveAll(tmp)
		}
	}()
	if err := os.MkdirAll(tmp, 0o755); err != nil {
		return err
	}
	if err := keepOnly(tmp, parts); err != nil { // another build's parts are of no use
		return err
	}
	for _, f := range o.Files {
		if err := fetchFile(filepath.Join(tmp, partName(f)), f, read); err != nil {
			return fmt.Errorf("%s: %w", f.Name, err)
		}
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dir, buildVersion)); err != nil && !os.IsNotExist(err) { // it names no files half replaced
		return err
	}
	for _, f := range o.Files { // a running handlined keeps the file it started from; a session's hook calls the new hl
		if err := os.Rename(filepath.Join(tmp, partName(f)), filepath.Join(dir, f.Name)); err != nil {
			return err
		}
	}
	return atomicfile.Write(filepath.Join(dir, buildVersion), o.Version+"\n")
}

// partName names what has arrived of f by its sum, so only the same file is gone on with.
func partName(f BuildFile) string { return f.Name + "." + strings.ToLower(f.Sum) }

// keepOnly removes every entry of dir that keep does not name.
func keepOnly(dir string, keep map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if !keep[e.Name()] {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// fetchFile reads what path lacks of f in pieces with read and checks its size and sha256. A file that does not check is removed.
func fetchFile(path string, f BuildFile, read func(name string, off int64) ([]byte, error)) error {
	out, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o755)
	if err != nil {
		return err
	}
	defer out.Close()
	h := sha256.New()
	off, err := io.Copy(h, out) // what an earlier fetch left; writes go on after it
	if err != nil {
		return err
	}
	resumed := off > 0
	for off < f.Size {
		data, err := read(f.Name, off)
		if err != nil {
			return err
		}
		if len(data) == 0 {
			return fmt.Errorf("the main computer sent %d of its %d bytes", off, f.Size)
		}
		if off+int64(len(data)) > f.Size {
			os.Remove(path)
			return &badBuild{fmt.Sprintf("the main computer sent more than its %d bytes", f.Size)}
		}
		h.Write(data)
		if _, err := out.Write(data); err != nil {
			return err
		}
		off += int64(len(data))
	}
	if sum := hex.EncodeToString(h.Sum(nil)); off != f.Size || sum != f.Sum {
		os.Remove(path)
		if resumed { // what was left on disk may be what is wrong: a later fetch tries again before the build is refused
			return fmt.Errorf("%w (sha256 %s)", errKeptWrong, sum)
		}
		return &badBuild{fmt.Sprintf("its sha256 is %s, not the %s the main computer named", sum, f.Sum)}
	}
	return out.Close()
}

// readPiece is one node.build.read over the link.
func (r *Runner) readPiece(name string, off int64) ([]byte, error) {
	l := r.linked()
	if l == nil {
		return nil, errors.New("the link to the main computer ended")
	}
	got, err := l.Call("node.build.read", map[string]any{"name": name, "offset": off}, hlclient.Quick)
	if err != nil {
		return nil, err
	}
	var piece struct {
		Data []byte `json:"data"`
	}
	if b, err := json.Marshal(got); err != nil || json.Unmarshal(b, &piece) != nil {
		return nil, errors.New("the main computer's answer is not a piece of the file")
	}
	return piece.Data, nil
}
