package workcopy

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/data/workrefs"
	"github.com/handline/handline/go/internal/workbundle"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/storetest"
)

func TestFinishRefIsRemovedWithoutAHeadCopy(t *testing.T) {
	for _, pulled := range []bool{false, true} {
		t.Run(map[bool]string{false: "already here", true: "pulled"}[pulled], func(t *testing.T) {
			r := newRig(t)
			var calls atomic.Int32
			p := r.puller(t, "", &calls)
			var sha string
			if pulled {
				sha = commit(t, r.wt, "named")
				export := workbundle.ExportRef(r.task, r.claim)
				git(t, r.wt, "update-ref", export, sha)
				p.Call = func(_ string, _ string, params map[string]any) (map[string]any, error) {
					calls.Add(1)
					answer, err := workbundle.Serve(t.TempDir(), "a1", r.wt, export, params["have"].([]string), params["offset"].(int64))
					if err != nil {
						return nil, err
					}
					data, _ := json.Marshal(answer)
					var result map[string]any
					_ = json.Unmarshal(data, &result)
					return result, nil
				}
			} else {
				sha = commit(t, r.main, "named")
			}
			for cycle := 0; cycle < 2; cycle++ {
				if _, err := p.BringFinish(context.Background(), "a1", "r1", r.theirs, r.task, r.claim, sha); err != nil {
					t.Fatal(err)
				}
				if r.heldSHA(t) != "" {
					t.Fatal("the finish changed the HEAD copy")
				}
				storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done' WHERE id = 1")
				if err := RemoveClosed(r.db, p.Home, time.Unix(int64(3000+cycle), 0), nil); err != nil {
					t.Fatal(err)
				}
				if gitrun.Run(r.main, "show-ref", "--verify", "--quiet", workrefs.FinishRef(r.task, r.claim)).RC == 0 {
					t.Fatal("finish ref remains")
				}
				var removed bool
				if err := r.db.QueryRow("SELECT removed_at IS NOT NULL FROM task_refs WHERE task = ? AND claim = ?", r.task, r.claim).Scan(&removed); err != nil || !removed {
					t.Fatalf("removed=%v: %v", removed, err)
				}
				storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = NULL WHERE id = 1")
			}
			if pulled && calls.Load() == 0 {
				t.Fatal("the commit was not pulled")
			}
		})
	}
}

func TestFinishFolderPreservesTheHeadCopyAndRejectsAClosedClaim(t *testing.T) {
	r := newRig(t)
	head := commit(t, r.main, "head")
	if err := workrefs.NoteCopied(r.db, r.task, r.claim, head, r.main, 1); err != nil {
		t.Fatal(err)
	}
	git(t, r.main, "update-ref", r.ref, head)
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	if _, err := p.BringFinish(context.Background(), "a1", "r1", r.theirs, r.task, r.claim, head); err != nil {
		t.Fatal(err)
	}
	row, err := workrefs.CurrentRow(r.db, r.task)
	if err != nil || row.SHA != head || row.Folder != r.main {
		t.Fatalf("head copy %+v: %v", row, err)
	}
	storetest.Exec(t, r.db, "UPDATE tasks SET done_evidence = 'done' WHERE id = 1")
	if noted, err := workrefs.NoteFinishFolder(r.db, r.task, r.claim, r.main); err != nil || noted {
		t.Fatalf("closed claim folder noted=%v: %v", noted, err)
	}
	if err := RemoveClosed(r.db, p.Home, time.Now(), nil); err != nil {
		t.Fatal(err)
	}
	for _, ref := range []string{r.ref, workrefs.FinishRef(r.task, r.claim)} {
		if gitrun.Run(r.main, "show-ref", "--verify", "--quiet", ref).RC == 0 {
			t.Fatalf("ref %s remains", ref)
		}
	}
	if _, err := p.BringFinish(context.Background(), "a1", "r1", r.theirs, r.task, r.claim, head); err == nil {
		t.Fatal("closed claim accepted")
	}
}

func TestBringFinishUsesAReachableCommitWithoutTheRunner(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.main, "already here")
	p := &Puller{DB: r.db, Self: "m0", Reach: func(string) string { return "offline" }}
	repo, err := p.BringFinish(context.Background(), "a1", "r1", r.theirs, r.task, r.claim, sha)
	if err != nil || repo != r.main || git(t, repo, "rev-parse", workrefs.FinishRef(r.task, r.claim)) != sha {
		t.Fatalf("repo=%q err=%v", repo, err)
	}
}

func TestBringFinishRetriesJoinTheExactCopy(t *testing.T) {
	r := newRig(t)
	sha := commit(t, r.wt, "named")
	var calls atomic.Int32
	p := r.puller(t, "", &calls)
	entered, release := make(chan struct{}), make(chan struct{})
	export := workbundle.ExportRef(r.task, r.claim)
	git(t, r.wt, "update-ref", export, sha)
	p.Call = func(_ string, _ string, params map[string]any) (map[string]any, error) {
		if calls.Add(1) == 1 {
			close(entered)
			<-release
		}
		if params["exact"] != sha {
			return nil, errors.New("wrong commit")
		}
		answer, err := workbundle.Serve(t.TempDir(), "a1", r.wt, export, params["have"].([]string), params["offset"].(int64))
		if err != nil {
			return nil, err
		}
		data, _ := json.Marshal(answer)
		var out map[string]any
		_ = json.Unmarshal(data, &out)
		return out, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	first := make(chan error, 1)
	go func() { _, err := p.BringFinish(ctx, "a1", "r1", r.theirs, r.task, r.claim, sha); first <- err }()
	<-entered
	if err := <-first; err == nil {
		t.Fatal("the first call did not time out")
	}
	second := make(chan error, 1)
	go func() {
		_, err := p.BringFinish(context.Background(), "a1", "r1", r.theirs, r.task, r.claim, sha)
		second <- err
	}()
	later := commit(t, r.wt, "later head")
	if err := workrefs.NoteReported(r.db, r.task, r.claim, "r1", "a1", r.theirs, later); err != nil {
		t.Fatal(err)
	}
	if err := workrefs.NoteCopied(r.db, r.task, r.claim, later, r.main, 1); err != nil {
		t.Fatal(err)
	}
	close(release)
	if err := <-second; err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || git(t, r.main, "rev-parse", workrefs.FinishRef(r.task, r.claim)) != sha || r.heldSHA(t) != later {
		t.Fatalf("calls=%d claim=%q", calls.Load(), r.heldSHA(t))
	}
}
