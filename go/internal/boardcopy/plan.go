package boardcopy

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/benbjohnson/litestream"
	"github.com/superfly/ltx"
)

// link is a file of a copy as Litestream names it, ltx/<level>/<min>-<max>.ltx: a snapshot (the snapshot level) holds the whole board
// as of max; a change file of a lower level holds the pages changed from min to max, and a higher level's file is the compaction of
// the lower ones it spans.
type link struct {
	File
	level    int
	min, max uint64
}

func (l link) snapshot() bool { return l.level == litestream.SnapshotLevel }

func parse(f File) (link, bool) {
	parts := strings.Split(f.Path, "/")
	if len(parts) != 3 || parts[0] != "ltx" {
		return link{}, false
	}
	level, err := strconv.Atoi(parts[1])
	if err != nil || level < 0 || level > litestream.SnapshotLevel {
		return link{}, false
	}
	lo, hi, err := ltx.ParseFilename(parts[2])
	if err != nil {
		return link{}, false
	}
	return link{File: f, level: level, min: uint64(lo), max: uint64(hi)}, true
}

func links(files []File) []link {
	var out []link
	for _, f := range files {
		if l, ok := parse(f); ok {
			out = append(out, l)
		}
	}
	return out
}

// newest is the snapshot of ls that reaches furthest, false when there is none.
func newest(ls []link) (link, bool) {
	var best link
	found := false
	for _, l := range ls {
		if l.snapshot() && (!found || l.max > best.max) {
			best, found = l, true
		}
	}
	return best, found
}

// chain is the run of change files of ls that carries a board as of transaction from furthest, and of those runs the one that costs
// least: each file starts at or before the transaction after the one reached so far and ends past it, as a restore takes them.
func chain(from uint64, ls []link, cost func(link) int64) (end uint64, run []link, total int64) {
	type step struct {
		cost int64
		prev uint64
		file int
	}
	best := map[uint64]step{from: {file: -1}}
	ends := []uint64{from}
	for _, l := range ls {
		if !l.snapshot() && l.max > from {
			ends = append(ends, l.max)
		}
	}
	sort.Slice(ends, func(i, j int) bool { return ends[i] < ends[j] })
	end = from
	for _, at := range ends {
		s, ok := best[at]
		if !ok {
			continue
		}
		end = at
		for i, l := range ls {
			if l.snapshot() || l.min > at+1 || l.max <= at {
				continue
			}
			c := s.cost + cost(l)
			if b, ok := best[l.max]; !ok || c < b.cost {
				best[l.max] = step{cost: c, prev: at, file: i}
			}
		}
	}
	for at := end; best[at].file >= 0; at = best[at].prev {
		run = append(run, ls[best[at].file])
	}
	for i, j := 0, len(run)-1; i < j; i, j = i+1, j-1 {
		run[i], run[j] = run[j], run[i]
	}
	return end, run, best[end].cost
}

func size(l link) int64 { return l.Size }

// plan is the files of the copy dir lists as files a mirror at base (its snapshot, nil with none) and upto (the last transaction it
// holds) should hold, in the order to send them: a snapshot, then the change files after it that reach the copy's last transaction for
// the fewest bytes still to send (left). It keeps the mirror's own snapshot while the changes after upto reach as far from it for no
// more bytes, so a mirror that keeps up pulls only the changes it lacks, from whichever level spans them in fewest bytes; it starts
// from the copy's newest snapshot when the mirror has none, or when the changes after upto are no longer all kept here. reach is the
// copy's last transaction.
func plan(files []File, base *link, upto uint64, left func(link) int64) (want []link, end, reach uint64) {
	ours := links(files)
	for _, l := range ours {
		reach = max(reach, l.max)
	}
	snap, hasSnap := newest(ours)
	if base != nil {
		end, run, cost := chain(max(upto, base.max), ours, left)
		if !hasSnap || snap.Path == base.Path {
			return append([]link{*base}, run...), end, reach
		}
		endB, runB, costB := chain(snap.max, ours, left)
		if end > endB || end == endB && cost <= costB+left(snap) {
			return append([]link{*base}, run...), end, reach
		}
		return append([]link{snap}, runB...), endB, reach
	}
	if !hasSnap {
		return nil, 0, reach
	}
	end, run, _ := chain(snap.max, ours, left)
	return append([]link{snap}, run...), end, reach
}

// foldTmp is where fold writes the snapshot it makes until it is whole.
const foldTmp = "fold.tmp"

// fold compacts base and the changes run after it into one snapshot as of the last change, as a restore would compact them, and then
// removes the files it replaces: a mirror that follows the board for days so holds about two snapshots at most, and never pulls a new
// one for it. It answers the snapshot it made.
func fold(dir string, base link, run []link) (link, error) {
	end := run[len(run)-1].max
	ins := append([]link{base}, run...)
	var rdrs []io.Reader
	for _, l := range ins {
		f, err := os.Open(filepath.Join(dir, filepath.FromSlash(l.Path)))
		if err != nil {
			return link{}, err
		}
		defer f.Close()
		rdrs = append(rdrs, f)
	}
	last, replay, err := ltx.PeekHeader(rdrs[len(rdrs)-1]) // the fold takes its checksums as the last change has them, as a restore does
	if err != nil {
		return link{}, err
	}
	rdrs[len(rdrs)-1] = replay
	level := filepath.Join(dir, "ltx", strconv.Itoa(litestream.SnapshotLevel))
	tmp := filepath.Join(level, foldTmp)
	out, err := os.OpenFile(tmp, os.O_RDWR|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return link{}, err
	}
	defer os.Remove(tmp)
	c, err := ltx.NewCompactor(out, rdrs)
	if err == nil {
		if last.NoChecksum() {
			c.HeaderFlags = ltx.HeaderFlagNoChecksum
		}
		err = c.Compact(context.Background())
	}
	if err == nil {
		err = out.Sync()
	}
	var info os.FileInfo
	if err == nil {
		info, err = out.Stat()
	}
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return link{}, fmt.Errorf("board copy: folding the mirror: %w", err)
	}
	name := ltx.FormatFilename(ltx.TXID(base.min), ltx.TXID(end))
	if err := os.Rename(tmp, filepath.Join(level, name)); err != nil {
		return link{}, err
	}
	for _, l := range ins {
		if err := os.Remove(filepath.Join(dir, filepath.FromSlash(l.Path))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return link{}, err
		}
	}
	folded, _ := parse(File{Path: "ltx/" + strconv.Itoa(litestream.SnapshotLevel) + "/" + name, Size: info.Size()})
	return folded, nil
}
