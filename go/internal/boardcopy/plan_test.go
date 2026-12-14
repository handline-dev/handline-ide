package boardcopy

import (
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

// f is a file of a copy by its level, transactions and size.
func f(level int, lo, hi uint64, size int64) File {
	return File{Path: fmt.Sprintf("ltx/%d/%016x-%016x.ltx", level, lo, hi), Size: size}
}

// A mirror pulls only the change files after the last one it holds, from whichever level spans them in fewest bytes, and never the
// newer snapshot; it pulls a snapshot only with none, or when the changes after its own are gone here or cost more.
func TestAMirrorPullsOnlyTheChangesItLacks(t *testing.T) {
	s1, s2 := f(9, 1, 100, 6000), f(9, 1, 400, 6000)
	cases := []struct {
		name string
		copy []File
		base *File
		upto uint64
		want []File
	}{
		{"none held: the newest snapshot, then its changes",
			[]File{s1, s2, f(0, 401, 401, 5), f(0, 402, 402, 5)}, nil, 0,
			[]File{s2, f(0, 401, 401, 5), f(0, 402, 402, 5)}},
		{"kept up: only the newer change, not the newer snapshot nor the minute file over what it holds",
			[]File{s1, s2, f(1, 101, 400, 900), f(0, 399, 399, 5), f(0, 400, 400, 5), f(0, 401, 401, 5)}, &s1, 400,
			[]File{s1, f(0, 401, 401, 5)}},
		{"away for hours: the hourly files, then the minute and the transaction ones after them",
			[]File{s1, f(9, 1, 200, 6000), f(1, 101, 160, 300), f(1, 161, 220, 300), f(2, 101, 220, 200), f(1, 221, 230, 40), f(0, 231, 231, 5)}, &s1, 100,
			[]File{s1, f(2, 101, 220, 200), f(1, 221, 230, 40), f(0, 231, 231, 5)}},
		{"its changes gone here: the newest snapshot",
			[]File{s2, f(1, 300, 400, 900), f(0, 401, 401, 5)}, &s1, 120,
			[]File{s2, f(0, 401, 401, 5)}},
		{"the newer snapshot arrived: the changes after it",
			[]File{s2, f(0, 401, 401, 5), f(0, 402, 402, 5)}, &s2, 401,
			[]File{s2, f(0, 402, 402, 5)}},
		{"its changes cost more than a snapshot: the snapshot",
			[]File{s1, s2, f(1, 101, 400, 9000), f(0, 401, 401, 5)}, &s1, 100,
			[]File{s2, f(0, 401, 401, 5)}},
		{"its own folded snapshot, which the copy never had, with the changes it holds that the copy dropped",
			[]File{s2, f(0, 501, 501, 5)}, &File{Path: f(9, 1, 450, 6100).Path, Size: 6100}, 500,
			[]File{f(9, 1, 450, 6100), f(0, 501, 501, 5)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var base *link
			if c.base != nil {
				l, _ := parse(*c.base)
				base = &l
			}
			got, _, _ := plan(c.copy, base, c.upto, size)
			var paths []File
			for _, l := range got {
				paths = append(paths, l.File)
			}
			if !reflect.DeepEqual(paths, c.want) {
				t.Fatalf("plan:\n got %v\nwant %v", paths, c.want)
			}
		})
	}
}

// put writes fl into the copy in dir, zeros of its size.
func put(t *testing.T, dir string, fl File) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(fl.Path))
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, make([]byte, fl.Size), 0o600); err != nil {
		t.Fatal(err)
	}
}

// A mirror that follows by the minute is sent the minute files and none of the transaction files after them, and holds all once it has
// the last minute; one a master hands over to is sent the transactions too.
func TestAMirrorFollowsByTheMinuteUnlessItMustHoldTheLastChange(t *testing.T) {
	dir := t.TempDir()
	s := f(9, 1, 100, 60)
	for _, fl := range []File{s, f(1, 101, 160, 30), f(0, 159, 159, 5), f(0, 160, 160, 5), f(0, 161, 161, 5), f(0, 162, 162, 5)} {
		put(t, dir, fl)
	}
	sent := func(at At, follow Follow) (paths []string, current bool) {
		ans, err := Changes(dir, at, 1<<20, follow)
		if err != nil {
			t.Fatal(err)
		}
		for _, p := range ans.Send {
			paths = append(paths, p.Path)
		}
		return paths, ans.Current
	}
	if got, _ := sent(At{Snapshot: &s, Upto: 100}, ByMinute); !reflect.DeepEqual(got, []string{f(1, 101, 160, 30).Path}) {
		t.Fatalf("by the minute it is sent %v", got)
	}
	if got, current := sent(At{Snapshot: &s, Upto: 160}, ByMinute); got != nil || !current {
		t.Fatalf("at the last minute it is sent %v, current %v", got, current)
	}
	want := []string{f(0, 161, 161, 5).Path, f(0, 162, 162, 5).Path}
	if got, current := sent(At{Snapshot: &s, Upto: 160}, EachTransaction); !reflect.DeepEqual(got, want) || current {
		t.Fatalf("handed over to, it is sent %v, current %v", got, current)
	}
}

// A pull says where the mirror is in a few hundred bytes however many files it holds, read from its folder once; a snapshot that
// arrives starts its chain anew, and once nothing more is coming the old snapshot and its changes go.
func TestAPullSaysWhereTheMirrorIsNotWhatItHolds(t *testing.T) {
	dir := t.TempDir()
	s1 := f(9, 1, 100, 6000)
	put(t, dir, s1)
	for tx := uint64(101); tx <= 3100; tx++ {
		put(t, dir, f(0, tx, tx, 1))
	}
	m := &Mirror{Dir: dir}
	at, err := m.At()
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(at)
	if len(b) > 1024 || at.Upto != 3100 || at.Snapshot == nil || *at.Snapshot != s1 {
		t.Fatalf("a mirror of 3,001 files says %d bytes: %s", len(b), b)
	}
	piece := func(fl File) Piece {
		data := make([]byte, fl.Size)
		sum := sha256.Sum256(data)
		return Piece{Path: fl.Path, Size: fl.Size, Data: data, Sum: hex.EncodeToString(sum[:])}
	}
	s2 := f(9, 1, 4000, 7000)
	if err := m.Take(Answer{Send: []Piece{piece(s2)}, More: true}); err != nil {
		t.Fatal(err)
	}
	if files, _ := List(dir); len(files) != 3002 {
		t.Fatalf("the old chain went before the new one had all arrived: %d files", len(files))
	}
	if err := m.Take(Answer{Send: []Piece{piece(f(0, 4001, 4001, 1))}}); err != nil {
		t.Fatal(err)
	}
	files, _ := List(dir)
	if want := []File{f(0, 4001, 4001, 1), s2}; !reflect.DeepEqual(files, want) {
		t.Fatalf("the mirror holds %v, want %v", files, want)
	}
	if at, _ := m.At(); at.Upto != 4001 || *at.Snapshot != s2 {
		t.Fatalf("the mirror says it is at %v", at)
	}
}

// A mirror that holds the snapshot pulls only change files after it, restores to the board's last write from the snapshot and that
// chain, as a promotion does, folds them into one snapshot of its own once they outgrow it, and then still pulls only changes.
func TestAMirrorRestoresFromItsSnapshotAndChainAndFoldsThem(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "db.sqlite")
	board, err := storetest.OpenAt(t, path)
	if err != nil {
		t.Fatal(err)
	}
	defer board.Close()
	c, err := Start(path, Dir(dir), "b1")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Stop() }()
	if ans, err := Changes(Dir(dir), At{}, 1, EachTransaction); err != nil || !strings.HasPrefix(ans.Board, "b1 ") {
		t.Fatalf("the copy says it is of %q, want the board and when its folder was begun: %v", ans.Board, err)
	}
	mirror := filepath.Join(t.TempDir(), "board-copy")
	write := func(prefix string, n int) int {
		for i := 0; i < n; i++ {
			if _, err := board.Exec("INSERT INTO meta(name, value, updated) VALUES(?, randomblob(3000), 0)", fmt.Sprintf("%s-%d", prefix, i)); err != nil {
				t.Fatal(err)
			}
		}
		var want int
		if err := board.QueryRow("SELECT COUNT(*) FROM meta").Scan(&want); err != nil {
			t.Fatal(err)
		}
		return want
	}
	restored := func() int {
		dest := filepath.Join(t.TempDir(), "restored.sqlite")
		if err := Restore(mirror, dest); err != nil {
			return -1
		}
		r, err := sql.Open("sqlite", dest)
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		n := -1
		_ = r.QueryRow("SELECT COUNT(*) FROM meta").Scan(&n) // n stays -1: not restored yet
		return n
	}
	catchUp := func(want int) (sent []string) {
		t.Helper()
		for end := time.Now().Add(10 * time.Second); ; time.Sleep(100 * time.Millisecond) {
			sent = append(sent, pull(t, Dir(dir), mirror, 64<<10)...)
			if restored() == want {
				return sent
			}
			if time.Now().After(end) {
				t.Fatalf("the mirror restores %d meta rows, the board has %d", restored(), want)
			}
		}
	}
	snapshots := func() (n int) {
		files, _ := List(mirror)
		for _, l := range links(files) {
			if l.snapshot() {
				n++
			}
		}
		return n
	}
	catchUp(write("first", 5))
	if snapshots() != 1 {
		t.Fatalf("the mirror holds %d snapshots", snapshots())
	}
	if sent := catchUp(write("then", 200)); len(sent) == 0 || anyIn(sent, "ltx/9/") || overlap(sent) {
		t.Fatalf("a mirror holding the snapshot pulled %v", sent)
	}
	if err := (&Mirror{Dir: mirror}).Fold(); err != nil {
		t.Fatal(err)
	}
	files, _ := List(mirror)
	if len(files) != 1 || snapshots() != 1 {
		t.Fatalf("after the fold the mirror holds %v", files)
	}
	if got, want := restored(), write("", 0); got != want {
		t.Fatalf("the folded mirror restores %d meta rows, the board has %d", got, want)
	}
	if sent := catchUp(write("after", 3)); len(sent) == 0 || anyIn(sent, "ltx/9/") || overlap(sent) {
		t.Fatalf("a mirror holding its own folded snapshot pulled %v", sent)
	}
	if snapshots() != 1 {
		t.Fatalf("its folded snapshot was let go: %d snapshots", snapshots())
	}
}

// A mirror of another copy (another board, or the same one begun again on a promotion) is cleared before it takes this one's files.
func TestAMirrorOfAnotherCopyIsCleared(t *testing.T) {
	mirror := t.TempDir()
	if err := os.MkdirAll(filepath.Join(mirror, "ltx", "9"), 0o700); err != nil {
		t.Fatal(err)
	}
	held := filepath.Join(mirror, "ltx", "9", "0000000000000001-0000000000000005.ltx")
	if err := os.WriteFile(held, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mirror, mirrorMarker), []byte("b1 a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if cleared, err := Adopt(mirror, "b1 a"); err != nil || cleared {
		t.Fatalf("a mirror of this copy was cleared: %v %v", cleared, err)
	}
	if cleared, err := Adopt(mirror, "b1 b"); err != nil || !cleared {
		t.Fatalf("a mirror of the copy begun again was kept: %v %v", cleared, err)
	}
	if files, _ := List(mirror); len(files) != 0 {
		t.Fatalf("a mirror of another copy kept %v", files)
	}
}

// overlap is whether two of the files sent hold the same transaction: a level and its compaction both.
func overlap(paths []string) bool {
	var ls []link
	for _, p := range paths {
		if l, ok := parse(File{Path: p}); ok && !l.snapshot() {
			ls = append(ls, l)
		}
	}
	for i := range ls {
		for j := range i {
			if ls[i].min <= ls[j].max && ls[j].min <= ls[i].max {
				return true
			}
		}
	}
	return false
}

func anyIn(paths []string, prefix string) bool {
	for _, p := range paths {
		if strings.HasPrefix(p, prefix) {
			return true
		}
	}
	return false
}
