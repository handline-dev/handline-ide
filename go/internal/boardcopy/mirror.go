package boardcopy

import (
	"errors"
	"io/fs"
	"os"
	"slices"
)

// At is where a mirror is, as its pull tells the master: its snapshot (none before the first has arrived), the last transaction its
// snapshot and the changes after it restore to, and the files it is still receiving with the bytes it has. It stays a few hundred
// bytes however many files the mirror holds.
type At struct {
	Snapshot *File  `json:"snapshot,omitempty"`
	Upto     uint64 `json:"upto"`
	Parts    []File `json:"parts,omitempty"`
}

// Mirror is a runner's mirror of the copy in Dir as it keeps it between pulls, so a pull walks no folder: read from Dir at the first
// pull and after Forget, then kept from what each pull brings. Its chain is its snapshot and the changes after it that follow on; any
// other file it holds (a snapshot it moved on from with its changes, a file of no chain) is removed once a pull brings nothing more,
// so it never drops a file before what replaces it has arrived. One caller at a time.
type Mirror struct {
	Dir string

	read  bool
	base  link // its snapshot, when has
	has   bool
	run   []link
	upto  uint64
	parts map[string]int64
	drop  []string
}

// Forget has the next pull read the mirror from Dir again: after Dir was cleared or changed by another hand, or a pull failed midway.
func (m *Mirror) Forget() { m.read = false }

func (m *Mirror) load() error {
	files, err := List(m.Dir)
	if err != nil {
		return err
	}
	parts, err := Parts(m.Dir)
	if err != nil {
		return err
	}
	ls := links(files)
	m.has, m.run, m.upto, m.drop = false, nil, 0, nil
	for _, s := range ls { // the snapshot whose chain reaches furthest, the newer of two that reach as far
		if !s.snapshot() {
			continue
		}
		end, run, _ := chain(s.max, ls, size)
		if !m.has || end > m.upto || end == m.upto && s.max > m.base.max {
			m.base, m.run, m.upto, m.has = s, run, end, true
		}
	}
	kept := map[string]bool{}
	for _, l := range m.chain() {
		kept[l.Path] = true
	}
	for _, f := range files {
		if !kept[f.Path] {
			m.drop = append(m.drop, f.Path)
		}
	}
	m.parts = map[string]int64{}
	for _, p := range parts {
		m.parts[p.Path] = p.Size
	}
	m.read = true
	return nil
}

func (m *Mirror) chain() []link {
	if !m.has {
		return nil
	}
	return append([]link{m.base}, m.run...)
}

// At is where the mirror is now, for the next pull.
func (m *Mirror) At() (At, error) {
	if !m.read {
		if err := m.load(); err != nil {
			return At{}, err
		}
	}
	var at At
	if m.has {
		at.Snapshot, at.Upto = &File{Path: m.base.Path, Size: m.base.Size}, m.upto
	}
	for p, n := range m.parts {
		at.Parts = append(at.Parts, File{Path: p, Size: n})
	}
	return at, nil
}

// Take writes what a pull answered into the mirror (Apply). A snapshot that arrives starts the chain anew, the old one to be removed;
// a change file that follows on extends it. Once nothing more is coming it removes what it no longer needs, and folds its chain
// when the changes have outgrown the snapshot.
func (m *Mirror) Take(ans Answer) error {
	if err := m.take(ans); err != nil {
		m.Forget()
		return err
	}
	return nil
}

func (m *Mirror) take(ans Answer) error {
	if err := Apply(m.Dir, ans.Send); err != nil {
		return err
	}
	for _, p := range ans.Send {
		if p.Sum == "" {
			m.parts[p.Path] = p.Offset + int64(len(p.Data))
			continue
		}
		delete(m.parts, p.Path)
		l, ok := parse(File{Path: p.Path, Size: p.Size})
		switch {
		case ok && l.snapshot():
			for _, old := range m.chain() {
				m.drop = append(m.drop, old.Path)
			}
			m.base, m.run, m.upto, m.has = l, nil, l.max, true
		case ok && m.has && l.min <= m.upto+1 && l.max > m.upto:
			m.run, m.upto = append(m.run, l), l.max
		case !slices.ContainsFunc(m.chain(), func(c link) bool { return c.Path == p.Path }): // sent again, it stays in the chain
			m.drop = append(m.drop, p.Path)
		}
	}
	if ans.More {
		return nil
	}
	still := map[string]bool{}
	for _, p := range ans.Send {
		still[p.Path] = true
	}
	for p := range m.parts { // nothing more is coming: a file still half here will not be, its source gone from the copy
		if !still[p] {
			m.drop = append(m.drop, p+partSuffix)
			delete(m.parts, p)
		}
	}
	for _, g := range m.drop {
		p, err := inside(m.Dir, g)
		if err != nil {
			return err
		}
		if err := os.Remove(p); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	m.drop = nil
	return m.Fold()
}

// Fold makes the mirror hold one snapshot again once the changes after its snapshot are as large as the snapshot (fold).
func (m *Mirror) Fold() error {
	if !m.read {
		if err := m.load(); err != nil {
			return err
		}
	}
	var total int64
	for _, l := range m.run {
		total += l.Size
	}
	if !m.has || len(m.run) == 0 || total < m.base.Size {
		return nil
	}
	folded, err := fold(m.Dir, m.base, m.run)
	if err != nil {
		m.Forget()
		return err
	}
	m.base, m.run = folded, nil
	return nil
}
