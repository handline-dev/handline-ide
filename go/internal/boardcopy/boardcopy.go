// Package boardcopy is the copy of the board the owner's machines keep (docs/several-machines.md section 4): Litestream, as a
// library inside the master, writes each committed change of the board to a folder on the master (Copier); each of the owner's runners
// pulls what it lacks of that folder in pieces (Changes on the master, Apply on the runner); a copy restores to a board file (Restore).
package boardcopy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/benbjohnson/litestream"
	"github.com/benbjohnson/litestream/file"
	"github.com/superfly/ltx"
)

// Dir is where a home keeps the board's copy: the master's replica, a runner's mirror of it.
func Dir(home string) string { return filepath.Join(home, "board-copy") }

// Snapshot and Keep bound the folder: a full snapshot this often, and a snapshot older than Keep dropped with the changes before the
// newest one dropped, so at most two snapshots are kept, and the changes of the last Keep to Keep+Snapshot. The changes go in three
// levels: each committed transaction (level 0), those compacted each minute (level 1) and each hour (level 2). Measured on a live
// board of about 1 GB (a 625 MB snapshot) they come to about 290, 75 and 22 MB an hour, so a mirror away for a night of 12 hours
// catches up by the hourly ones in about 260 MB, where a snapshot is 625 MB.
const (
	Snapshot = 12 * time.Hour
	Keep     = 12 * time.Hour
)

// levels are the change levels the copy keeps, each compacted from the one below at its interval.
var levels = litestream.CompactionLevels{{Level: 0}, {Level: 1, Interval: time.Minute}, {Level: 2, Interval: time.Hour}}

// TrimEvery is how often the minute files an hourly file spans are dropped, all but the last hour's: the hourly ones carry the same
// changes in fewer bytes, and Litestream itself keeps every level back to the snapshot before the newest.
const TrimEvery = 10 * time.Minute

// marker holds the id of the board a folder is the copy of (kept in the board itself, so a board made anew has another) and when the
// folder was begun: a folder made for another board (a runner's mirror, a -db elsewhere, a board set aside) is cleared before
// Litestream writes into it, and begun again its transactions start again, so a mirror tells the two apart (Adopt). It is the
// master's own and never sent as a file.
const marker = ".board"

// mirrorMarker is the copy a runner's mirror is of, as the master's copy says it (Answer.Board). Not the master's own
// marker: a mirror made the master's folder on a promotion is cleared before Litestream writes into it.
const mirrorMarker = ".mirror"

// Adopt makes the mirror in dir one of the copy board: a mirror of another copy, or of none said yet, is cleared first (cleared),
// since what it holds says nothing of this one. An empty board leaves it as it is.
func Adopt(dir, board string) (cleared bool, err error) {
	if board == "" {
		return false, nil
	}
	if b, err := os.ReadFile(filepath.Join(dir, mirrorMarker)); err == nil && string(b) == board {
		return false, nil
	}
	if err := os.RemoveAll(dir); err != nil {
		return false, err
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, err
	}
	return true, os.WriteFile(filepath.Join(dir, mirrorMarker), []byte(board), 0o600)
}

// Copier is Litestream replicating the board file to Dir on the master.
type Copier struct {
	store *litestream.Store
	stop  chan struct{}
	done  chan struct{}
}

// Start starts replicating board (the database file) to dir; id is the board's own id (BoardID). Stop it after the board's own
// connections have closed.
func Start(board, dir, id string) (*Copier, error) {
	if b, err := os.ReadFile(filepath.Join(dir, marker)); err != nil || string(b) != id && !strings.HasPrefix(string(b), id+" ") {
		if err := os.RemoveAll(dir); err != nil {
			return nil, err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, err
		}
		line := id + " " + strconv.FormatInt(time.Now().UnixNano(), 36) // a folder begun anew: its transactions start again
		if err := os.WriteFile(filepath.Join(dir, marker), []byte(line), 0o600); err != nil {
			return nil, err
		}
	}
	quiet := slog.New(slog.NewTextHandler(log.Writer(), &slog.HandlerOptions{Level: slog.LevelWarn}))
	db := litestream.NewDB(board)
	db.Logger = quiet
	client := file.NewReplicaClient(dir)
	rep := litestream.NewReplicaWithClient(db, client)
	db.Replica, client.Replica = rep, rep
	store := litestream.NewStore([]*litestream.DB{db}, levels)
	store.SnapshotInterval, store.SnapshotRetention, store.Logger = Snapshot, Keep, quiet
	if err := store.Open(context.Background()); err != nil {
		return nil, fmt.Errorf("board copy: %w", err)
	}
	c := &Copier{store: store, stop: make(chan struct{}), done: make(chan struct{})}
	go c.trimming(db, client)
	return c, nil
}

func (c *Copier) trimming(db *litestream.DB, client *file.ReplicaClient) {
	defer close(c.done)
	for {
		select {
		case <-c.stop:
			return
		case <-time.After(TrimEvery):
		}
		if err := trim(db, client); err != nil {
			db.Logger.Warn("board copy: trimming the minute files", "error", err)
		}
	}
}

// trim drops the minute files that end before the hourly file before the newest does.
func trim(db *litestream.DB, client *file.ReplicaClient) error {
	ctx := context.Background()
	const useMetadata = false
	itr, err := client.LTXFiles(ctx, 2, 0, useMetadata)
	if err != nil {
		return err
	}
	var hours []uint64
	for itr.Next() {
		hours = append(hours, uint64(itr.Item().MaxTXID))
	}
	if err := itr.Close(); err != nil {
		return err
	}
	if len(hours) < 2 {
		return nil
	}
	sort.Slice(hours, func(i, j int) bool { return hours[i] < hours[j] })
	return db.EnforceRetentionByTXID(ctx, 1, ltx.TXID(hours[len(hours)-2]+1))
}

// Synced writes every change committed to the board so far into the copy's folder, and answers the last transaction the folder then
// holds: a mirror whose files reach it (Upto) holds every one of those changes.
func (c *Copier) Synced(ctx context.Context) (uint64, error) {
	var last uint64
	for _, db := range c.store.DBs() {
		if err := db.SyncAndWait(ctx); err != nil {
			return 0, fmt.Errorf("board copy: %w", err)
		}
		pos, err := db.Pos()
		if err != nil {
			return 0, fmt.Errorf("board copy: %w", err)
		}
		last = max(last, uint64(pos.TXID))
	}
	return last, nil
}

// Stop stops replicating.
func (c *Copier) Stop() error {
	close(c.stop)
	<-c.done
	return c.store.Close(context.Background())
}

// File is one file of a copy by its path under the folder and its size; a name Litestream writes is never written again, so the two
// say whether a mirror holds it.
type File struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// Piece is part of a file a pull sends: Data at Offset of the file Path of Size bytes; the last piece carries the whole file's Sum.
type Piece struct {
	Path   string `json:"path"`
	Size   int64  `json:"size"`
	Offset int64  `json:"offset"`
	Data   []byte `json:"data"`
	Sum    string `json:"sum,omitempty"`
}

// List is every whole file under dir, by path: none that a writer has not renamed in yet (.tmp, a mirror's .part).
func List(dir string) ([]File, error) {
	var out []File
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() || strings.HasSuffix(p, ".tmp") || strings.HasSuffix(p, partSuffix) || d.Name() == marker || d.Name() == mirrorMarker {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) { // compacted away meanwhile
				return nil
			}
			return err
		}
		rel, err := filepath.Rel(dir, p)
		if err != nil {
			return err
		}
		out = append(out, File{Path: filepath.ToSlash(rel), Size: info.Size()})
		return nil
	})
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, err
}

// Answer is what one pull sends a mirror: the pieces of the files it lacks, and once nothing is left to send, the paths it holds that
// it no longer needs (Gone). More is what is left for the next pull; Current says the mirror then holds every change the copy has;
// Board is the copy's marker, which the mirror keeps (Adopt).
type Answer struct {
	Send    []Piece  `json:"send"`
	Gone    []string `json:"gone"`
	More    bool     `json:"more"`
	Current bool     `json:"-"`
	Board   string   `json:"board,omitempty"`
}

// Changes is what a mirror holding have (whole files) and parts (files it has the first bytes of) lacks of the copy in dir, up to limit
// bytes in all: the files plan picks, in its order. Gone comes only once every piece has been sent, so a mirror never drops a file
// before what replaces it has arrived.
func Changes(dir string, have, parts []File, limit int64) (Answer, error) {
	files, err := List(dir)
	if err != nil {
		return Answer{}, err
	}
	var ans Answer
	if b, err := os.ReadFile(filepath.Join(dir, marker)); err == nil {
		ans.Board = string(b)
	}
	held, part := map[string]bool{}, map[string]int64{}
	for _, f := range have {
		held[f.Path] = true
	}
	for _, f := range parts {
		part[f.Path] = f.Size
	}
	from := func(l link) int64 {
		if off := part[l.Path]; off >= 0 && off <= l.Size {
			return off
		}
		return 0
	}
	left := func(l link) int64 {
		if held[l.Path] {
			return 0
		}
		return l.Size - from(l)
	}
	want, end, reach := plan(files, have, left)
	keep := map[string]bool{}
	var size int64
	for _, l := range want {
		keep[l.Path] = true
		if held[l.Path] {
			continue
		}
		if size >= limit {
			ans.More = true
			continue
		}
		p, err := piece(dir, l.File, from(l), limit-size)
		if errors.Is(err, fs.ErrNotExist) { // compacted away meanwhile: the next pull plans again, and nothing after it leaves a gap
			ans.More = true
			break
		}
		if err != nil {
			return Answer{}, err
		}
		size += int64(len(p.Data)) + entryCost
		ans.Send = append(ans.Send, p)
		if p.Offset+int64(len(p.Data)) < l.Size {
			ans.More = true
		}
	}
	if !ans.More {
		for _, f := range have {
			if !keep[f.Path] {
				ans.Gone = append(ans.Gone, f.Path)
			}
		}
		sort.Strings(ans.Gone)
		if n := max(int((limit-size)/entryCost), 1); len(ans.Gone) > n { // the rest in the next answer: nothing is left to send by then
			ans.Gone, ans.More = ans.Gone[:n], true
		}
	}
	ans.Current = len(ans.Send) == 0 && len(ans.Gone) == 0 && end >= reach
	return ans, nil
}

// entryCost is what an answer spends on one piece or one gone path beyond its data, counted against the answer's bytes.
const entryCost = 256

// piece reads up to n bytes of f from off, with the file's sum when they reach its end.
func piece(dir string, f File, off, n int64) (Piece, error) {
	h, err := os.Open(filepath.Join(dir, filepath.FromSlash(f.Path)))
	if err != nil {
		return Piece{}, err
	}
	defer h.Close()
	data := make([]byte, min(n, f.Size-off))
	if _, err := h.ReadAt(data, off); err != nil && !errors.Is(err, io.EOF) {
		return Piece{}, err
	}
	p := Piece{Path: f.Path, Size: f.Size, Offset: off, Data: data}
	if off+int64(len(data)) == f.Size {
		sum := sha256.New()
		if _, err := h.Seek(0, io.SeekStart); err != nil {
			return Piece{}, err
		}
		if _, err := io.Copy(sum, h); err != nil {
			return Piece{}, err
		}
		p.Sum = hex.EncodeToString(sum.Sum(nil))
	}
	return p, nil
}

// partSuffix marks a file a mirror is still receiving.
const partSuffix = ".part"

// Parts is the files dir is still receiving, each with the bytes it has.
func Parts(dir string) ([]File, error) {
	var out []File
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if !d.Type().IsRegular() || !strings.HasSuffix(p, partSuffix) {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, strings.TrimSuffix(p, partSuffix))
		if err != nil {
			return err
		}
		out = append(out, File{Path: filepath.ToSlash(rel), Size: info.Size()})
		return nil
	})
	return out, err
}

// Apply writes what a pull sent into dir: each piece into the file's .part at its offset, and a file whose last piece came, checked
// against its sum, synced and renamed in, so no partial file is ever under its own name; then the gone ones are removed. A path that
// leaves dir is refused.
func Apply(dir string, send []Piece, gone []string) error {
	for _, p := range send {
		dest, err := inside(dir, p.Path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(dest), 0o700); err != nil {
			return err
		}
		flags := os.O_RDWR | os.O_CREATE
		if p.Offset == 0 {
			flags |= os.O_TRUNC
		}
		f, err := os.OpenFile(dest+partSuffix, flags, 0o600)
		if err != nil {
			return err
		}
		_, err = f.WriteAt(p.Data, p.Offset)
		if err == nil && p.Sum != "" {
			err = finish(f, dest, p)
		}
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			os.Remove(dest + partSuffix) // sent again whole on the next pull
			return err
		}
		if p.Sum != "" {
			if err := os.Rename(dest+partSuffix, dest); err != nil {
				return err
			}
		}
	}
	for _, g := range gone {
		p, err := inside(dir, g)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}

// finish checks the received file against the sum its last piece carried and syncs it, before it is renamed in.
func finish(f *os.File, dest string, p Piece) error {
	if err := f.Truncate(p.Size); err != nil {
		return err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return err
	}
	sum := sha256.New()
	if _, err := io.Copy(sum, f); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != p.Sum {
		return fmt.Errorf("board copy: %s arrived otherwise than sent", p.Path)
	}
	return f.Sync()
}

func inside(dir, rel string) (string, error) {
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if r, err := filepath.Rel(dir, p); err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("board copy: %q is not inside the copy", rel)
	}
	return p, nil
}

// Restore makes a board file at dest from the copy in dir.
func Restore(dir, dest string) error {
	client := file.NewReplicaClient(dir)
	rep := litestream.NewReplicaWithClient(nil, client)
	client.Replica = rep
	opt := litestream.NewRestoreOptions()
	opt.OutputPath = dest
	return rep.Restore(context.Background(), opt)
}

// DropParts removes the files dir was receiving that are not among sent: their sources are gone from the copy, so they never finish.
func DropParts(dir string, sent []Piece) error {
	parts, err := Parts(dir)
	if err != nil {
		return err
	}
	still := map[string]bool{}
	for _, p := range sent {
		still[p.Path] = true
	}
	for _, f := range parts {
		if !still[f.Path] {
			p, err := inside(dir, f.Path)
			if err != nil {
				return err
			}
			if err := os.Remove(p + partSuffix); err != nil && !errors.Is(err, fs.ErrNotExist) {
				return err
			}
		}
	}
	return nil
}
