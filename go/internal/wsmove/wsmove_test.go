package wsmove

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/movestate"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

// machine is a machine as a move reaches it: a source answers its stream in one piece, a target takes it; fail fails the op it names.
type machine struct {
	name string
	fail string
	// origin, when set, is the remote the source says its folder has; refuseClone has a target refuse to clone it, and cloneFails not answer.
	origin      string
	refuseClone bool
	cloneFails  bool
	mu          sync.Mutex
	ops         []string
	gone        []string       // the paths a remove was given
	kept        []string       // the folders a remove was told to keep
	packed      map[string]any // what pack was asked
	// clones are the clones it was given, each "<url> <path>"
	clones []string
	// board, when set, has each op note the stage the move is in as it is called: "<op>:<stage>:<done>/<total>".
	board *movestate.Board
	seen  []string
	// onOp, when set, is called as op begins, before it answers.
	onOp map[string]func()
	// reaped is the folders the last reap was given.
	reaped []string
}

func (f *machine) Name() string { return f.name }

func (f *machine) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ops = append(f.ops, op)
	if hook := f.onOp[op]; hook != nil {
		hook()
	}
	if op == f.fail {
		return nil, errors.New("no room left on the disk")
	}
	if f.board != nil {
		v, _ := f.board.Get(1)
		f.seen = append(f.seen, op+":"+v.Stage+":"+strconv.FormatInt(v.Done, 10)+"/"+strconv.FormatInt(v.Total, 10))
	}
	switch op {
	case "plan", "pack":
		man := projectdir.Manifest{Folders: []string{"/w/shop"}, Worktrees: []projectdir.Worktree{{Path: "/w/shop.worktrees.noindex/bob-1", Of: "/w/shop"}},
			Repos: []projectdir.Repo{{Folder: "/w/shop", Origin: f.origin, Kept: []string{"/w/shop/data"}}}}
		if op == "plan" {
			return map[string]any{"manifest": man}, nil
		}
		f.packed = p
		man.Repos[0].Cloned = slices.Contains(clonedOf(p), "/w/shop")
		return map[string]any{"bytes": 3, "manifest": man}, nil
	case "status":
		return map[string]any{"made": 0, "placing": false}, nil
	case "reap":
		f.reaped, _ = p["dirs"].([]string)
		return map[string]any{"removed": []any{}}, nil
	case "have":
		return map[string]any{"have": map[string][]string{"/w/shop": {"abc"}}}, nil
	case "read":
		return map[string]any{"data": "dGFy", "eof": true, "sha256": "abc"}, nil
	case "clone":
		f.clones = append(f.clones, p["url"].(string)+" "+p["path"].(string))
		if f.refuseClone {
			return nil, rpc.Refused("git clone failed: Repository not found", "state", "")
		}
		if f.cloneFails {
			return nil, errors.New("the link dropped")
		}
	case "remove":
		f.gone = append(f.gone, p["paths"].([]string)...)
		if keep, ok := p["keep"].([]string); ok {
			f.kept = append(f.kept, keep...)
		}
	}
	return map[string]any{"accepted": true}, nil
}

func clonedOf(p map[string]any) []string {
	list, _ := p["cloned"].([]string)
	return list
}

func (f *machine) did(op string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, o := range f.ops {
		if o == op {
			return true
		}
	}
	return false
}

// session is an agent's session as the move sees it: busy for the first busy looks, then at its prompt.
type session struct {
	alive  bool
	busy   int
	closed bool
	letGo  bool
}

type rigged struct {
	m        *Mover
	mini     *machine // the master's own, where shop is
	air      *machine
	mu       sync.Mutex // guards what the session ports read and write while a move runs
	sessions map[string]*session
	held     map[string]string
	events   []string
	// blockers say why a busy session is, by agent.
	blockers map[string]string
}

// rig is the master m0 (Mac mini) with shop and its agents a1 and a2 on it, and the runner r1 (MacBook Air), both On and online.
func rig(t *testing.T) *rigged {
	t.Helper()
	d, err := store.Open(filepath.Join(t.TempDir(), "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	for _, q := range []sqltext.SQL{
		"INSERT INTO devices(id, person, name, token_hash, created) VALUES('dev_m0', 'p1', 'Mac mini', 'h0', 1), ('dev_r1', 'p1', 'MacBook Air', 'h1', 1)",
		"INSERT INTO nodes(id, device, joined_at, working) VALUES('m0', 'dev_m0', 1, 1), ('r1', 'dev_r1', 2, 1)",
		"INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(1, 'shop', '/w/shop', 1, 'm0')",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'bob', 'p1', 1), (2, 1, 'ann', 'p1', 1)",
	} {
		storetest.Exec(t, d, q)
	}
	r := &rigged{mini: &machine{name: "Mac mini"}, air: &machine{name: "MacBook Air"}, held: map[string]string{},
		sessions: map[string]*session{"a1": {alive: true}, "a2": {}}, blockers: map[string]string{}}
	ports := Sessions{
		Blocker: func(a string) string { return r.blockers[a] },
		Alive:   func(a string) bool { r.mu.Lock(); defer r.mu.Unlock(); return r.sessions[a].alive },
		Idle: func(a string) bool {
			r.mu.Lock()
			defer r.mu.Unlock()
			s := r.sessions[a]
			if s.busy > 0 {
				s.busy--
				return false
			}
			return true
		},
		Close: func(a string) (bool, string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.sessions[a].alive, r.sessions[a].closed = false, true
			r.events = append(r.events, "close "+a)
			return true, ""
		},
		LetGo: func(a string) (bool, string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.sessions[a].letGo = true
			r.events = append(r.events, "let go "+a)
			return true, ""
		},
		Forget: func(a string) {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.events = append(r.events, "forget "+a)
		},
	}
	r.m = &Mover{DB: d, Self: "m0", Here: r.mini, Poll: time.Millisecond, Wait: time.Hour,
		Machine: func(node string) (projectdir.Remote, error) {
			if node == "r1" {
				return r.air, nil
			}
			return nil, errors.New("not linked")
		},
		State: func(node string) nodes.State {
			if node == "r1" {
				return nodes.State{Up: true}
			}
			return nodes.State{Since: time.Now(), Why: nodes.DownNotLinked}
		},
		Hold:     func(ws, why string) { r.held[ws] = why; r.events = append(r.events, "hold") },
		Unhold:   func(ws string) { delete(r.held, ws); r.events = append(r.events, "unhold") },
		Sessions: func() (Sessions, bool) { return ports, true }}
	return r
}

func (r *rigged) machineOf(t *testing.T) string {
	t.Helper()
	var m string
	if err := r.m.DB.QueryRow("SELECT machine FROM workspaces WHERE id = 1").Scan(&m); err != nil {
		t.Fatal(err)
	}
	return m
}

func TestAMoveHoldsNewTurnsWaitsForTheTurnUnderWayLetsEachSessionGoThenCopiesAndSetsTheMachine(t *testing.T) {
	r := rig(t)
	r.sessions["a1"].busy = 3
	said, err := r.m.Move("shop", "r1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(said, "shop moved to MacBook Air") || r.machineOf(t) != "r1" {
		t.Fatalf("%q %s", said, r.machineOf(t))
	}
	if strings.Join(r.events, ",") != "hold,let go a2,close a1,let go a1,forget a1,forget a2,unhold" {
		t.Fatalf("events %v", r.events)
	}
	if !r.sessions["a1"].closed || !r.sessions["a2"].letGo || len(r.held) != 0 {
		t.Fatal("a session was not let go, or the hold stayed")
	}
	if !r.mini.did("pack") || !r.air.did("unpacked") || r.mini.did("remove") {
		t.Fatalf("mini %v air %v", r.mini.ops, r.air.ops)
	}
	old := oldCopies(t, r.m)
	if len(old) != 1 || factsOf(old[0]).From != "m0" || factsOf(old[0]).To != "r1" || old[0].Subject != "w1" || old[0].Stage != "done" || old[0].Said == "" {
		t.Fatalf("kept %+v", old)
	}
}

func TestATurnThatDoesNotEndInTheWaitRefusesTheMoveAndKeepsTheProject(t *testing.T) {
	r := rig(t)
	r.m.Wait = 20 * time.Millisecond
	r.sessions["a1"].busy = 1 << 30
	_, err := r.m.Move("w1", "r1")
	if err == nil || !strings.Contains(err.Error(), "bob still in a turn after 0 seconds") || !strings.Contains(err.Error(), "shop did not move") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "m0" || r.mini.did("pack") || len(r.held) != 0 {
		t.Fatal("the move went on, or its hold stayed")
	}
}

func TestAFailedCopyLeavesTheProjectWhereItWasAndSaysWhy(t *testing.T) {
	r := rig(t)
	r.air.fail = "write"
	_, err := r.m.Move("shop", "r1")
	if err == nil || !strings.Contains(err.Error(), "The move to MacBook Air stopped at send, so shop stays on Mac mini") ||
		!strings.Contains(err.Error(), "no room left on the disk") {
		t.Fatalf("err %v", err)
	}
	if r.machineOf(t) != "m0" || !r.air.did("abort") || !r.mini.did("abort") || len(r.held) != 0 {
		t.Fatalf("machine %s air %v mini %v", r.machineOf(t), r.air.ops, r.mini.ops)
	}
	if old := oldCopies(t, r.m); len(old) != 0 {
		t.Fatalf("kept %+v", old)
	}
	if strings.Contains(strings.Join(r.events, ","), "forget") {
		t.Fatalf("a conversation was dropped for a move that did not happen: %v", r.events)
	}
}

func TestAMoveFromOrToAMachineOffOrOfflineIsRefusedWithWords(t *testing.T) {
	r := rig(t)
	r.m.VersionWhy = func(string) string { return "it runs Handline v0, not the main computer's v1: update to take work" }
	if _, err := r.m.Move("shop", "r1"); err == nil || !strings.HasSuffix(err.Error(), "MacBook Air runs Handline v0, not the main computer's v1: update to take work.") {
		t.Fatalf("err %v", err)
	}
	r.m.State = func(string) nodes.State { return nodes.State{Since: time.Now(), Why: nodes.DownNotLinked} }
	if _, err := r.m.Move("shop", "r1"); err == nil || !strings.HasSuffix(err.Error(), "MacBook Air is offline: shop can move there when it is back.") {
		t.Fatalf("err %v", err)
	}
	storetest.Exec(t, r.m.DB, "UPDATE nodes SET working = 0 WHERE id = 'r1'")
	if _, err := r.m.Move("shop", "r1"); err == nil || !strings.Contains(err.Error(), "MacBook Air is set to Off") {
		t.Fatalf("err %v", err)
	}
	if _, err := r.m.Move("shop", "m0"); err == nil || !strings.Contains(err.Error(), "shop is on Mac mini already") {
		t.Fatalf("err %v", err)
	}
	if len(r.events) != 0 {
		t.Fatalf("a refused move held or let go: %v", r.events)
	}
}

func TestTheOldFoldersGoAtTheNextSweepOnceTheMachineIsSet(t *testing.T) {
	r := rig(t)
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.mini.gone, ",") != "/w/shop,/w/shop.worktrees.noindex/bob-1" || strings.Join(r.mini.kept, ",") != "/w/shop/data" {
		t.Fatalf("removed %v, keeping %v", r.mini.gone, r.mini.kept)
	}
	if old := oldCopies(t, r.m); len(old) != 0 {
		t.Fatalf("kept %+v", old)
	}
	if err := r.m.Sweep(); err != nil || len(r.mini.gone) != 2 {
		t.Fatalf("removed again: %v %v", err, r.mini.gone)
	}
}

func TestOldFoldersWaitForClaimCopies(t *testing.T) {
	r := rig(t)
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	r.m.PreserveCopies = func([]string) error { return fmt.Errorf("copy failed") }
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if r.mini.did("remove") {
		t.Fatal("removed old folders despite failed copy")
	}
	r.m.PreserveCopies = func(folders []string) error {
		if len(folders) == 0 {
			t.Fatal("old folders were not passed")
		}
		return nil
	}
	if err := r.m.Sweep(); err != nil || !r.mini.did("remove") {
		t.Fatalf("did not remove after copying: %v", err)
	}
}

func TestAProjectMovedBackKeepsItsOldCopy(t *testing.T) {
	r := rig(t)
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	storetest.Exec(t, r.m.DB, "UPDATE workspaces SET machine = 'm0' WHERE id = 1")
	if err := r.m.Sweep(); err != nil || r.mini.did("remove") {
		t.Fatalf("removed the folders of a project that is back: %v", err)
	}
	if old := oldCopies(t, r.m); len(old) != 0 {
		t.Fatalf("kept %+v", old)
	}
}

func TestAMoveThatHasNoMoverIsRolledBackAndClosedWithAWordThatIsTrue(t *testing.T) {
	r := rig(t)
	// A move the daemon began and died under: its record is open, and it had made the folder on the target.
	storetest.Exec(t, r.m.DB, `INSERT INTO actions(kind, subject, state, stage, facts, started_at)
		VALUES('move', 'w1', 'running', 'send', '{"from":"m0","to":"r1","made_on_target":["/w/shop"]}', 1)`)
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.air.gone, ",") != "/w/shop" || r.machineOf(t) != "m0" {
		t.Fatalf("removed on the target %v, machine %s", r.air.gone, r.machineOf(t))
	}
	row := lastMove(t, r.m, 1)
	if row.State != actions.Failed || len(factsOf(row).Made) != 0 || row.Said != "The move to MacBook Air stopped when the daemon restarted, so shop stays on Mac mini." {
		t.Fatalf("%+v", row)
	}
	// An unreachable target is tried again at the next pass: the move ended at once, and its cleanup stays pending.
	storetest.Exec(t, r.m.DB, `INSERT INTO actions(kind, subject, state, stage, facts, started_at)
		VALUES('move', 'w1', 'running', 'clone', '{"from":"m0","to":"r2","made_on_target":["/w/shop"]}', 1)`)
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if running, _ := actions.Of(r.m.DB, kind, actions.Running); len(running) != 0 {
		t.Fatalf("a move with no mover still runs: %+v", running)
	}
	pending, _ := actions.Of(r.m.DB, kind, actions.Failed)
	var waiting []actions.Row
	for _, p := range pending {
		if factsOf(p).Cleanup {
			waiting = append(waiting, p)
		}
	}
	if len(waiting) != 1 || factsOf(waiting[0]).To != "r2" || len(factsOf(waiting[0]).Made) != 1 {
		t.Fatalf("pending %+v", waiting)
	}
}

func TestWhatADeadMoveMadeIsKeptWhenTheProjectIsOnThatMachineNow(t *testing.T) {
	r := rig(t)
	storetest.Exec(t, r.m.DB, `INSERT INTO actions(kind, subject, state, stage, facts, started_at)
		VALUES('move', 'w1', 'running', 'place', '{"from":"m0","to":"r1","made_on_target":["/w/shop"]}', 1)`)
	storetest.Exec(t, r.m.DB, "UPDATE workspaces SET machine = 'r1' WHERE id = 1") // a later move put the project there
	if err := r.m.Sweep(); err != nil {
		t.Fatal(err)
	}
	if len(r.air.gone) != 0 {
		t.Fatalf("the project that arrived since was removed: %v", r.air.gone)
	}
	row := lastMove(t, r.m, 1)
	if row.State != actions.Failed || factsOf(row).Cleanup || len(factsOf(row).Made) != 0 {
		t.Fatalf("%+v", row)
	}
}

func TestAMoveThatFailsIsClosedWithItsReasonAndLeavesNothingForTheSweep(t *testing.T) {
	r := rig(t)
	r.air.fail = "write"
	if _, err := r.m.Move("shop", "r1"); err == nil {
		t.Fatal("no failure")
	}
	row := lastMove(t, r.m, 1)
	if row.State != actions.Failed || !strings.Contains(row.Said, "The move to MacBook Air stopped") || len(factsOf(row).Made) != 0 {
		t.Fatalf("%+v", row)
	}
	gone := len(r.air.gone)
	if err := r.m.Sweep(); err != nil || len(r.air.gone) != gone {
		t.Fatalf("a sweep removed more on the target after the move cleaned up: %v %v", err, r.air.gone)
	}
}

func TestAMoveReportsEachStageWithItsTrueCountsAndIsGoneBeforeAndAfter(t *testing.T) {
	r := rig(t)
	board := r.m.board()
	r.mini.board, r.air.board = board, board
	if _, ok := board.Get(1); ok {
		t.Fatal("a move before it began")
	}
	var waiting []string
	ports, _ := r.m.Sessions()
	idle := ports.Idle
	ports.Idle = func(a string) bool {
		if v, ok := board.Get(1); ok && v.Stage == movestate.Wait {
			waiting = append(waiting, strings.Join(v.Waiting, "+")+":"+strconv.FormatInt(v.Done, 10)+"/"+strconv.FormatInt(v.Total, 10))
		}
		return idle(a)
	}
	r.m.Sessions = func() (Sessions, bool) { return ports, true }
	r.sessions["a1"].busy = 1
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := board.Get(1); ok {
		t.Fatal("a move after it ended")
	}
	if strings.Join(waiting, ",") != ":0/0,bob:1/2" {
		t.Fatalf("waiting %v", waiting)
	}
	if got := strings.Join(r.mini.seen, ","); got != "plan:wait:0/0,plan:wait:2/2,pack:send:0/0,read:send:0/3" {
		t.Fatalf("source saw %s", got)
	}
	if got := strings.Join(r.air.seen, ","); got != "fit:wait:0/0,unpack:send:0/3,write:send:0/3,unpacked:place:0/1" {
		t.Fatalf("target saw %s", got)
	}
}

func TestAnOfflineMoveCountsItsClones(t *testing.T) {
	r, _ := offline(t)
	board := r.m.board()
	r.mini.board = board
	if _, err := r.m.Move("shop", "m0"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.mini.seen, ","); !strings.HasPrefix(got, "clone:clone:0/1") {
		t.Fatalf("target saw %s", got)
	}
	if _, ok := board.Get(1); ok {
		t.Fatal("a move after it ended")
	}
}

// folderWithARemote is a move of shop whose source says its folder has a remote.
func folderWithARemote(t *testing.T) *rigged {
	r := rig(t)
	r.mini.origin = "https://example.com/shop.git"
	r.mini.board, r.air.board = r.m.board(), r.m.board()
	return r
}

func TestAFolderWithARemoteIsClonedOnTheTargetAndOnlyWhatTheRemoteLacksIsSent(t *testing.T) {
	r := folderWithARemote(t)
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.air.clones, ","); got != "https://example.com/shop.git /w/shop" {
		t.Fatalf("cloned %s", got)
	}
	if got := strings.Join(r.air.seen, ","); got != "fit:wait:0/0,clone:clone:0/1,have:clone:1/1,unpack:send:0/3,write:send:0/3,unpacked:place:0/1" {
		t.Fatalf("target saw %s", got)
	}
	if got := strings.Join(r.mini.seen, ","); got != "plan:wait:0/0,plan:wait:2/2,pack:send:0/0,read:send:0/3" {
		t.Fatalf("source saw %s", got)
	}
	if got := strings.Join(clonedOf(r.mini.packed), ","); got != "/w/shop" {
		t.Fatalf("the source was told %v cloned", got)
	}
	if r.mini.did("remove") || len(r.air.gone) != 0 {
		t.Fatalf("a finished move removed something: %v %v", r.mini.gone, r.air.gone)
	}
}

func TestAFolderTheTargetRefusesToCloneIsSentWholeInstead(t *testing.T) {
	r := folderWithARemote(t)
	r.air.refuseClone = true
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if r.air.did("have") || len(clonedOf(r.mini.packed)) != 0 || r.machineOf(t) != "r1" {
		t.Fatalf("air %v packed %v", r.air.ops, r.mini.packed)
	}
}

func TestAMoveThatFailsAtAStageSaysWhichAndKeepsTheProjectAndTheClonesGo(t *testing.T) {
	for _, c := range []struct {
		stage string
		set   func(r *rigged)
	}{
		{"clone", func(r *rigged) { r.air.cloneFails = true }},
		{"send", func(r *rigged) { r.air.fail = "write" }},
		{"place", func(r *rigged) { r.air.fail = "unpacked" }},
	} {
		t.Run(c.stage, func(t *testing.T) {
			r := folderWithARemote(t)
			c.set(r)
			_, err := r.m.Move("shop", "r1")
			if err == nil || !strings.Contains(err.Error(), "stopped at "+c.stage+", so shop stays on Mac mini: ") {
				t.Fatalf("err %v", err)
			}
			if r.machineOf(t) != "m0" || r.mini.did("remove") || len(r.held) != 0 {
				t.Fatalf("machine %s mini %v", r.machineOf(t), r.mini.ops)
			}
			// Whatever the target may have cloned is removed, an unanswered clone included.
			if !slices.Contains(r.air.gone, "/w/shop") {
				t.Fatalf("removed on the target: %v", r.air.gone)
			}
			if old := oldCopies(t, r.m); len(old) != 0 {
				t.Fatalf("kept %+v", old)
			}
		})
	}
}

func TestAMoveCancelledWhileItWaitsLeavesTheProjectAndTheBoardClean(t *testing.T) {
	r := rig(t)
	r.sessions["a1"].busy = 1 << 30
	if err := r.m.Cancel("shop"); err == nil || !strings.Contains(err.Error(), "not moving") {
		t.Fatalf("a cancel with no move under way: %v", err)
	}
	done := make(chan error, 1)
	go func() { _, err := r.m.Move("shop", "r1"); done <- err }()
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		if v, ok := r.m.board().Get(1); ok && v.Stage == movestate.Wait {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the move never began")
		}
	}
	if err := r.m.Cancel("shop"); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err == nil || !strings.Contains(err.Error(), "was cancelled") {
		t.Fatalf("move answered %v", err)
	}
	if _, ok := r.m.board().Get(1); ok || r.machineOf(t) != "m0" || r.mini.did("pack") || len(r.held) != 0 {
		t.Fatal("the move left something behind")
	}
}

// A cancel at any stage after the wait stops the move at its next step, gives both machines up and leaves the project where it was.
func TestAMoveCancelledWhileItIsSentOrPlacedLeavesTheProjectWhereItWas(t *testing.T) {
	for _, c := range []struct {
		stage string
		set   func(r *rigged, cancel func())
	}{
		{"send", func(r *rigged, cancel func()) { r.mini.onOp = map[string]func(){"read": cancel} }},
		{"place", func(r *rigged, cancel func()) { r.air.onOp = map[string]func(){"unpacked": cancel} }},
	} {
		t.Run(c.stage, func(t *testing.T) {
			r := rig(t)
			c.set(r, func() {
				if err := r.m.Cancel("shop"); err != nil {
					t.Error(err)
				}
			})
			if _, err := r.m.Move("shop", "r1"); err == nil || !strings.Contains(err.Error(), "was cancelled") {
				t.Fatalf("err %v", err)
			}
			if r.machineOf(t) != "m0" || len(r.held) != 0 || r.mini.did("remove") {
				t.Fatalf("machine %s, mini %v", r.machineOf(t), r.mini.ops)
			}
			if !r.air.did("abort") && !r.mini.did("abort") && !slices.Contains(r.air.gone, "/w/shop") {
				t.Fatalf("nothing was given up: air %v", r.air.ops)
			}
			row, found, err := actions.Last(r.m.DB, kind, actor.Key(actor.Workspace, 1))
			if err != nil || !found || row.State != actions.Cancelled {
				t.Fatalf("%+v %v %v", row, found, err)
			}
		})
	}
}

func TestAMoveThatLeftWaitCannotBeCancelled(t *testing.T) {
	r := rig(t)
	b := r.m.board()
	b.Begin(1, "r1", time.Now())
	if !b.Leave(1) {
		t.Fatal("leave refused")
	}
	if err := r.m.Cancel("shop"); err == nil || !strings.Contains(err.Error(), "can no longer be cancelled") {
		t.Fatalf("err %v", err)
	}
}

// Every check a move can make is made before the first agent is held or stopped: a refusal there costs the project nothing.
func TestAMoveThatCannotGoIsRefusedBeforeAnyAgentIsHeldOrStopped(t *testing.T) {
	for _, c := range []struct {
		name, want string
		set        func(r *rigged)
	}{
		{"the source cannot plan it", "Mac mini could not pack it: no room left on the disk", func(r *rigged) { r.mini.fail = "plan" }},
		{"the target cannot take it", "MacBook Air cannot take it: no room left on the disk", func(r *rigged) { r.air.fail = "fit" }},
		{"an agent cannot start there", "ann could not start on MacBook Air: none of its accounts can start there", func(r *rigged) {
			r.m.AgentWait = func(agent, node string) string {
				if agent == "a2" && node == "r1" {
					return "none of its accounts can start there"
				}
				return ""
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := rig(t)
			c.set(r)
			_, err := r.m.Move("shop", "r1")
			if err == nil || !strings.Contains(err.Error(), c.want) || !strings.Contains(err.Error(), "so shop did not move and nothing was stopped") {
				t.Fatalf("err %v", err)
			}
			if len(r.events) != 0 || r.machineOf(t) != "m0" || r.mini.did("pack") || r.air.did("unpack") {
				t.Fatalf("something was held, stopped or sent: %v mini %v air %v", r.events, r.mini.ops, r.air.ops)
			}
			if _, moving := r.m.board().Get(1); moving {
				t.Fatal("the board still says shop moves")
			}
		})
	}
}

// The target is asked with what the source planned, which asked for its size.
func TestThePreflightAsksTheTargetToFitWhatTheSourcePlanned(t *testing.T) {
	r := rig(t)
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if strings.Join(r.mini.ops[:2], ",") != "plan,plan" || r.air.ops[0] != "fit" {
		t.Fatalf("mini %v air %v", r.mini.ops, r.air.ops)
	}
}

// What holds a session names itself in the refusal: a turn, a prompt waiting for a person, background work.
func TestAMoveThatWaitsNamesWhatHoldsEachAgent(t *testing.T) {
	r := rig(t)
	r.m.Wait = 20 * time.Millisecond
	r.sessions["a1"].busy = 1 << 30
	r.blockers["a1"] = "waiting for your OK on a permission prompt"
	_, err := r.m.Move("shop", "r1")
	if err == nil || !strings.Contains(err.Error(), "bob still waiting for your OK on a permission prompt after 0 seconds") {
		t.Fatalf("err %v", err)
	}
	r.blockers["a1"] = "waiting for its 2 subagents"
	if _, err := r.m.Move("shop", "r1"); err == nil || !strings.Contains(err.Error(), "bob still waiting for its 2 subagents after") {
		t.Fatalf("err %v", err)
	}
}

// oldCopies are the moves done whose old copy is still on the machine it left.
func oldCopies(t *testing.T, m *Mover) (out []actions.Row) {
	t.Helper()
	done, err := actions.Of(m.DB, kind, actions.Done)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range done {
		if f := factsOf(row); f.OldRemovedAt == 0 && len(f.OldCopy) > 0 {
			out = append(out, row)
		}
	}
	return out
}

// lastMove is the newest move action of workspace ws.
func lastMove(t *testing.T, m *Mover, ws int64) actions.Row {
	t.Helper()
	row, found, err := actions.Last(m.DB, kind, actor.Key(actor.Workspace, ws))
	if err != nil || !found {
		t.Fatalf("no move action of workspace %d: %v", ws, err)
	}
	return row
}

// A move's record says, while it runs, that a cancel would undo it and how far it has come; at its point of no return it says the
// first no more.
func TestAMovesRecordCarriesItsProgressAndWhetherItCanBeCancelled(t *testing.T) {
	r := rig(t)
	key := actor.Key(actor.Workspace, 1)
	var seen []actions.Row
	look := func() {
		if row, found, err := actions.RunningFor(r.m.DB, kind, key); err == nil && found {
			seen = append(seen, row)
		}
	}
	r.mini.onOp = map[string]func(){"read": look}
	r.air.onOp = map[string]func(){"unpacked": look}
	if _, err := r.m.Move("shop", "r1"); err != nil {
		t.Fatal(err)
	}
	if len(seen) == 0 {
		t.Fatal("the hooks never ran")
	}
	var counted bool
	for _, row := range seen {
		if !row.Cancellable {
			t.Fatalf("a move before its commit is cancellable: %+v", row)
		}
		counted = counted || row.Progress != nil && row.Progress.Of > 0
	}
	if !counted {
		t.Fatalf("no stage of the move counted: %+v", seen)
	}
	done, _, _ := actions.Last(r.m.DB, kind, key)
	if done.State != actions.Done || done.Listed()["cancellable"] != false || done.Listed()["progress"] != nil {
		t.Fatalf("an ended move is not cancellable and counts no more: %+v", done.Listed())
	}
}

func TestAMoveThatLeftWaitIsNoLongerCancellableOnItsRecord(t *testing.T) {
	r := rig(t)
	if ok, err := r.m.begin(1, "m0", "r1", start{}); err != nil || !ok {
		t.Fatal(ok, err)
	}
	row, _, _ := actions.RunningFor(r.m.DB, kind, actor.Key(actor.Workspace, 1))
	if !row.Cancellable {
		t.Fatalf("a move begins cancellable: %+v", row)
	}
	if !r.m.leave(1) {
		t.Fatal("leave refused")
	}
	if row, _, _ = actions.RunningFor(r.m.DB, kind, actor.Key(actor.Workspace, 1)); row.Cancellable {
		t.Fatalf("a move that committed is cancellable: %+v", row)
	}
}
