package lentrun

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/testfiles"
)

func TestSnapshotListsAndLeavesPrivateUntrackedFiles(t *testing.T) {
	top := repo(t)
	write(t, filepath.Join(top, "tracked.key"), "tracked fixture")
	run(t, top, "add", "tracked.key")
	run(t, top, "commit", "-qm", "track a matching filename")
	testfiles.Write(t, top, map[string]string{
		"tracked.key": "tracked update", ".env": "private fixture", ".env.example": "example",
		"config/auth.json": "private fixture", "config/sign.p8": "private fixture",
		"config/.credentials.json": "private fixture", "config/profile.mobileprovision": "private fixture",
		" leading\nname.go": "source fixture",
	})
	run(t, top, "add", "-N", "config/sign.p8")
	before := run(t, top, "status", "--porcelain")
	commit, omitted, err := Snapshot(top)
	want := []string{".env", "config/.credentials.json", "config/auth.json", "config/profile.mobileprovision", "config/sign.p8"}
	if err != nil || !slices.Equal(omitted, want) {
		t.Fatalf("omitted %q, %v; want %q", omitted, err, want)
	}
	if after := run(t, top, "status", "--porcelain"); after != before {
		t.Fatalf("the caller's intent-only entry changed: %s", after)
	}
	for _, name := range omitted {
		if Blob(top, commit, name) != "" {
			t.Errorf("%q went into the snapshot", name)
		}
	}
	for name, want := range map[string]string{"tracked.key": "tracked update", ".env.example": "example", " leading\nname.go": "source fixture"} {
		if got := run(t, top, "show", commit+":"+name); got != want {
			t.Errorf("%q: %q, want %q", name, got, want)
		}
	}
}

func TestSnapshotFallsBackBeforeStagingLargeOrNestedUntrackedFiles(t *testing.T) {
	for _, fixture := range []struct {
		name string
		make func(*testing.T, string)
	}{
		{"large", func(t *testing.T, top string) {
			path := filepath.Join(top, "scratch", "oversize")
			write(t, path, "")
			if err := os.Truncate(path, maxUntrackedBytes+1); err != nil {
				t.Fatal(err)
			}
			run(t, top, "add", "-N", "scratch/oversize")
		}},
		{"nested", func(t *testing.T, top string) {
			dir := filepath.Join(top, "scratch", "nested")
			write(t, filepath.Join(dir, "file"), "nested data")
			run(t, dir, "init", "-q")
		}},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			top := repo(t)
			fixture.make(t, top)
			write(t, filepath.Join(top, "a.txt"), "a tracked change")
			before := run(t, top, "count-objects", "-v")
			status := run(t, top, "status", "--porcelain")
			if commit, _, err := Snapshot(top); commit != "" || err == nil || !strings.Contains(err.Error(), "scratch") {
				t.Fatalf("snapshot %q, %v", commit, err)
			}
			if after := run(t, top, "count-objects", "-v"); after != before {
				t.Fatalf("objects changed before the local fallback: %s", after)
			}
			if after := run(t, top, "status", "--porcelain"); after != status {
				t.Fatalf("real index changed before the local fallback: %s", after)
			}
		})
	}
}

func TestSnapshotCapsTheNumberOfUntrackedFiles(t *testing.T) {
	files := untrackedFiles{paths: make([]string, maxUntrackedFiles), folders: map[string]int64{"scratch": 0}}
	if err := files.checkSize(); err != nil {
		t.Fatal(err)
	}
	files.paths = append(files.paths, "scratch/one-more")
	if err := files.checkSize(); err == nil || !strings.Contains(err.Error(), "5,000 files") {
		t.Fatalf("file count over the limit: %v", err)
	}
}

func TestPruneReclaimsObjectsFromAnEvictedSnapshot(t *testing.T) {
	top, clone := repo(t), filepath.Join(t.TempDir(), "clone")
	if err := Clone(clone); err != nil {
		t.Fatal(err)
	}
	var tips []string
	for index := 0; index <= Kept; index++ {
		t.Setenv("GIT_COMMITTER_DATE", time.Unix(1_800_000_000+int64(index), 0).UTC().Format(time.RFC3339))
		write(t, filepath.Join(top, "snapshot.txt"), fmt.Sprint(index))
		commit, _, err := Snapshot(top)
		if err != nil {
			t.Fatal(err)
		}
		tips = append(tips, commit)
	}
	bundle := filepath.Join(t.TempDir(), "snapshots.bundle")
	if sent, err := Bundle(top, tips, nil, bundle); err != nil || !sent {
		t.Fatalf("bundle: %v %v", sent, err)
	}
	if err := Fetch(clone, bundle); err != nil {
		t.Fatal(err)
	}
	if err := Prune(clone); err != nil {
		t.Fatal(err)
	}
	have, err := Have(clone)
	if err != nil || len(have) != Kept || slices.Contains(have, tips[0]) {
		t.Fatalf("retained %v, %v", have, err)
	}
	removedBlob := Blob(top, tips[0], "snapshot.txt")
	if _, err := git(clone, nil, nil, "cat-file", "-e", removedBlob); err == nil {
		t.Fatalf("the evicted snapshot still has its blob %s", removedBlob)
	}
	if blob := Blob(clone, tips[Kept], "snapshot.txt"); blob == "" {
		t.Fatal("the newest snapshot has no blob")
	}

	t.Setenv("GIT_COMMITTER_DATE", "2020-01-01T00:00:00Z")
	write(t, filepath.Join(top, "snapshot.txt"), "backdated snapshot")
	backdated, _, err := Snapshot(top)
	if err != nil {
		t.Fatal(err)
	}
	next := filepath.Join(t.TempDir(), "next.bundle")
	if sent, err := Bundle(top, []string{backdated}, have, next); err != nil || !sent {
		t.Fatalf("bundle with an older tip: %v %v", sent, err)
	}
	if err := Fetch(clone, next); err != nil {
		t.Fatal(err)
	}
	if err := Checkout(clone, backdated); err != nil {
		t.Fatal(err)
	}
	if err := Prune(clone); err != nil {
		t.Fatal(err)
	}
	if read(filepath.Join(clone, "snapshot.txt")) != "backdated snapshot" {
		t.Fatal("the checked-out snapshot's files were lost")
	}
}
