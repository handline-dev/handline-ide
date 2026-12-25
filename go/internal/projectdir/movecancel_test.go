package projectdir

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
	"time"
)

// spy is a machine that tells which ops it was asked.
type spy struct {
	Remote
	mu  sync.Mutex
	ops []string
}

func (s *spy) Project(op string, p map[string]any, d time.Duration) (map[string]any, error) {
	s.mu.Lock()
	s.ops = append(s.ops, op)
	s.mu.Unlock()
	return s.Remote.Project(op, p, d)
}

func (s *spy) aborted() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, o := range s.ops {
		if o == "abort" {
			return true
		}
	}
	return false
}

func noStreams(t *testing.T) {
	t.Helper()
	streamsMu.Lock()
	defer streamsMu.Unlock()
	if len(streams) != 0 {
		t.Fatalf("%d streams left under way", len(streams))
	}
}

func TestACancelledCarryGivesBothSidesUpBeforeAnyPieceGoesOver(t *testing.T) {
	repo, _ := project(t)
	rec := &recorder{}
	to := &spy{Remote: rec}
	from := &spy{Remote: Here{Label: "Mac mini"}}
	cancelled := false
	_, err := CarryWatched(from, to, []string{repo}, &Watch{
		Cancelled: func() bool { return cancelled },
		Copying:   func(int64) { cancelled = true },
	})
	if !errors.Is(err, ErrCancelled) {
		t.Fatalf("err %v", err)
	}
	var stage *StageError
	if !errors.As(err, &stage) || stage.Stage != "send" {
		t.Fatalf("stopped at %v", err)
	}
	if len(rec.pieces) != 0 || !from.aborted() || !to.aborted() {
		t.Fatalf("pieces %d, abort on source %v, on target %v", len(rec.pieces), from.aborted(), to.aborted())
	}
	noStreams(t)
}

func TestACarryCancelledBeforeItStartsAsksNothingOfTheTarget(t *testing.T) {
	repo, _ := project(t)
	to := &spy{Remote: &recorder{}}
	_, err := CarryWatched(Here{Label: "Mac mini"}, to, []string{repo}, &Watch{Cancelled: func() bool { return true }})
	if !errors.Is(err, ErrCancelled) || len(to.ops) != 0 {
		t.Fatalf("err %v, ops %v", err, to.ops)
	}
}

// arrived is a project's stream sent to this machine as the target would have it, up to the last step: the unpacking, ready to put in
// place at the paths the project had before they were removed.
func arrived(t *testing.T) (id string, u *unpacking, sum string, repo, wt string) {
	repo, wt = project(t)
	rec := &recorder{}
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{repo}); err != nil {
		t.Fatal(err)
	}
	os.RemoveAll(repo)
	os.RemoveAll(filepath.Dir(wt))
	id = NewID()
	if _, err := Serve("unpack", map[string]any{"machine": "Studio", "id": id, "manifest": rec.manifest}); err != nil {
		t.Fatal(err)
	}
	for i, d := range rec.pieces {
		if _, err := Serve("write", map[string]any{"machine": "Studio", "id": id, "seq": json.Number(strconv.Itoa(i)), "data": d}); err != nil {
			t.Fatal(err)
		}
	}
	streamsMu.Lock()
	u = streams[id].un
	streamsMu.Unlock()
	return id, u, rec.sum, repo, wt
}

func TestAPlacingAskedToStopTakesAwayWhatItMadeAndSaysItWasGivenUp(t *testing.T) {
	id, u, sum, repo, wt := arrived(t)
	drop(id)
	u.finishing.Store(true)
	pl, done := startPlacing(id, u.m.Paths())
	defer done()
	u.placement = pl
	cancelPlacing(id)
	err := u.finish(sum)
	if err == nil || !IsRefusal(err) {
		t.Fatalf("err %v", err)
	}
	for _, p := range []string{repo, wt} {
		if _, err := os.Lstat(p); err == nil {
			t.Fatalf("%s was left", p)
		}
	}
	if entries, _ := os.ReadDir(filepath.Dir(repo)); len(entries) != 0 {
		t.Fatalf("left behind: %v", entries)
	}
}

func TestAPlacingStopsBetweenTwoWorktreesAndRollsBackTheFirst(t *testing.T) {
	id, u, sum, repo, wt := arrived(t)
	drop(id)
	u.finishing.Store(true)
	pl, done := startPlacing(id, u.m.Paths())
	defer done()
	u.placement = pl
	// The folder is put in place, then the worktree is asked after: the stop comes between them.
	go func() {
		for {
			if _, err := os.Lstat(repo); err == nil {
				cancelPlacing(id)
				return
			}
			time.Sleep(time.Microsecond)
		}
	}()
	err := u.finish(sum)
	if err == nil {
		t.Skip("the placing was over before the stop came")
	}
	if _, err := os.Lstat(repo); err == nil {
		t.Fatal("the folder stayed")
	}
	if _, err := os.Lstat(wt); err == nil {
		t.Fatal("the worktree stayed")
	}
}

func TestARemoveNeverTakesWhatAPlacingIsMaking(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "shop")
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatal(err)
	}
	move := NewID()
	_, done := startPlacing(move, []string{path})
	got, err := Serve("remove", map[string]any{"machine": "Air", "paths": []string{path}})
	if err != nil || countOf(got["removed"]) != 0 {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal("a path being placed was removed")
	}
	if st, _ := Serve("status", map[string]any{"machine": "Air", "id": move}); st["placing"] != true {
		t.Fatalf("status %v", st)
	}
	done()
	got, _ = Serve("remove", map[string]any{"machine": "Air", "paths": []string{path}})
	if countOf(got["removed"]) != 1 {
		t.Fatalf("after the placing ended: %v", got)
	}
	if st, _ := Serve("status", map[string]any{"machine": "Air", "id": move}); st["placing"] != false {
		t.Fatalf("status %v", st)
	}
}

// A target that does not answer the end of the copy is asked to give up its placing, and what it may still be making is not removed
// until it says none is under way.
func TestAPlaceNotAnsweredIsGivenUpAndNothingIsRemovedUnderIt(t *testing.T) {
	repo, _ := project(t)
	to := &stuck{ops: map[string]int{}, placingFor: 2}
	_, err := CarryWatched(Here{Label: "Mac mini"}, to, []string{repo}, &Watch{Settle: 10 * time.Second})
	if err == nil {
		t.Fatal("no error")
	}
	if to.ops["abort"] == 0 {
		t.Fatal("the placing was not asked to stop")
	}
	if to.removedWhilePlacing {
		t.Fatal("a remove was sent under a placing")
	}
	if to.ops["remove"] != 1 {
		t.Fatalf("removes %d: one once the target said it was done", to.ops["remove"])
	}
}

func TestAPlaceThatNeverEndsIsLeftAloneAndNothingIsRemoved(t *testing.T) {
	repo, _ := project(t)
	to := &stuck{ops: map[string]int{}, placingFor: 1 << 30}
	_, err := CarryWatched(Here{Label: "Mac mini"}, to, []string{repo}, &Watch{Settle: 50 * time.Millisecond})
	if err == nil || to.ops["remove"] != 0 {
		t.Fatalf("err %v, removes %d", err, to.ops["remove"])
	}
}

// stuck is a target whose "unpacked" is never answered, and which says it is placing for placingFor asks of "status".
type stuck struct {
	mu                  sync.Mutex
	ops                 map[string]int
	asked               int
	placingFor          int
	removedWhilePlacing bool
}

func (s *stuck) Name() string { return "Air" }

func (s *stuck) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ops[op]++
	switch op {
	case "unpacked":
		return nil, errors.New("the link dropped")
	case "status":
		s.asked++
		return map[string]any{"made": 0, "placing": s.asked <= s.placingFor}, nil
	case "remove":
		if s.asked <= s.placingFor {
			s.removedWhilePlacing = true
		}
	}
	return map[string]any{"accepted": true}, nil
}

// An abort reaches a stream whose read is blocked on the source's work: it does not wait for the read to end.
func TestAnAbortDoesNotWaitForAReadBlockedOnTheSource(t *testing.T) {
	r, w := io.Pipe()
	defer w.Close()
	id := NewID()
	s := &stream{pack: &packing{r: r, h: sha256.New()}}
	if err := addStream(id, s); err != nil {
		t.Fatal(err)
	}
	read := make(chan error, 1)
	go func() {
		_, err := Serve("read", map[string]any{"machine": "Mac mini", "id": id, "seq": 0})
		read <- err
	}()
	time.Sleep(50 * time.Millisecond) // the read holds the stream and waits for bytes
	aborted := make(chan struct{})
	go func() {
		_, _ = Serve("abort", map[string]any{"machine": "Mac mini", "id": id})
		close(aborted)
	}()
	select {
	case <-aborted:
	case <-time.After(5 * time.Second):
		t.Fatal("the abort waited for the read")
	}
	select {
	case err := <-read:
		if err == nil {
			t.Fatal("the read went on")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the read was not ended by the abort")
	}
}

// Each worktree is staged beside the path it is made at, so putting it in place is a rename on its own volume.
func TestAWorktreeIsStagedBesideItsOwnPath(t *testing.T) {
	rec := &recorder{}
	r, _ := project(t)
	if _, err := Carry(Here{Label: "Mac mini"}, rec, []string{r}); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(t.TempDir(), "elsewhere", "deep")
	var m Manifest
	if err := decode(rec.manifest, &m); err != nil {
		t.Fatal(err)
	}
	for i := range m.Worktrees {
		if !m.Worktrees[i].Inside {
			m.Worktrees[i].Path = filepath.Join(other, "wt")
		}
	}
	for i := range m.Folders {
		m.Folders[i] = filepath.Join(t.TempDir(), "f")
	}
	m.Repos = nil
	id := NewID()
	if _, err := Serve("unpack", map[string]any{"machine": "Studio", "id": id, "manifest": m}); err != nil {
		t.Fatal(err)
	}
	defer abort(id)
	streamsMu.Lock()
	u := streams[id].un
	streamsMu.Unlock()
	if len(u.wstaged) != 1 {
		t.Fatalf("staged %v", u.wstaged)
	}
	for _, dir := range u.wstaged {
		if filepath.Dir(dir) == filepath.Dir(m.Folders[0]) || filepath.Dir(dir) == u.staged[0] {
			t.Fatalf("staged with the first folder: %s", dir)
		}
		if filepath.Dir(dir) != existingAbove(filepath.Join(other, "wt")) {
			t.Fatalf("staged at %s", dir)
		}
	}
}
