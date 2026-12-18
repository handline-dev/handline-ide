package office

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
)

// row is an office as kept: its version, the version it was last reset at, its layout as arranged (nil while nobody arranged it) and
// as last offered, and the arrangement the last reset set aside (nil: none) with the reset version it had then.
type row struct {
	version, reset, asideReset int64
	layout, offered, aside     *Layout
}

func decode(raw sql.NullString) (*Layout, error) {
	if !raw.Valid {
		return nil, nil
	}
	var l Layout
	if err := json.Unmarshal([]byte(raw.String), &l); err != nil {
		return nil, err
	}
	return &l, nil
}

// load is workspace ws's office, the zero row when nothing is kept for it.
func load(q db.Q, ws int64) (row, error) {
	var r row
	var layout, offered, aside sql.NullString
	err := q.QueryRow("SELECT version, reset, layout, offered, aside, aside_reset FROM office_layouts WHERE workspace = ?", ws).
		Scan(&r.version, &r.reset, &layout, &offered, &aside, &r.asideReset)
	if errors.Is(err, sql.ErrNoRows) {
		return r, nil
	}
	if err != nil {
		return r, err
	}
	if r.layout, err = decode(layout); err != nil {
		return r, err
	}
	if r.offered, err = decode(offered); err != nil {
		return r, err
	}
	r.aside, err = decode(aside)
	return r, err
}

// saveOffer keeps l as what ws's office starts from, at the next version when the office was kept before: a change made from an
// earlier offer named pieces that may now be others.
func saveOffer(q db.Q, ws int64, l *Layout, by string, at int64) error {
	b, err := json.Marshal(l)
	if err != nil {
		return err
	}
	_, err = q.Exec(`INSERT INTO office_layouts(workspace, offered, by, at) VALUES(?, ?, ?, ?) ON CONFLICT(workspace) DO UPDATE
		SET offered = excluded.offered, version = version + 1, change = NULL, by = excluded.by, said = '', at = excluded.at`, ws, string(b), by, at)
	return err
}

// record is one change kept: who made it, when, what they sent, what they said, and what each piece was and became.
type record struct {
	by, said string
	at       int64
	ops      []Op
	touched  []Touch
	undoes   *int64
	deskUpto *int64 // for a desk put in by Desks, and an undo of one: the newest agent of the team then
}

// how is what a commit does to an office: a change keeps the layout given; a reset sets the arrangement aside, in place of any set aside
// before, and keeps the layout given (nil: as the app would draw it again); a restore puts back the arrangement set aside with the
// reset version it had, so the changes made on it are undone across again.
type how string

const (
	aChange  how = "change"
	aReset   how = "reset"
	aRestore how = "restore"
)

// commit keeps l as ws's office at the next version as h says, with the change rec that made it, and returns that version and the
// change's id (0 for a reset or a restore, which are no change).
func commit(q db.Q, ws int64, l *Layout, rec record, h how) (int64, int64, error) {
	var layout any
	if l != nil {
		b, err := json.Marshal(l)
		if err != nil {
			return 0, 0, err
		}
		layout = string(b)
	}
	if _, err := q.Exec("INSERT INTO office_layouts(workspace) VALUES(?) ON CONFLICT(workspace) DO NOTHING", ws); err != nil {
		return 0, 0, err
	}
	var version int64
	// each right-hand side reads the row as it was before this update
	if err := q.QueryRow(`UPDATE office_layouts SET version = version + 1,
		layout = CASE ?1 WHEN 'restore' THEN aside ELSE ?2 END,
		reset = CASE ?1 WHEN 'reset' THEN version + 1 WHEN 'restore' THEN aside_reset ELSE reset END,
		aside = CASE WHEN ?1 = 'reset' AND layout IS NOT NULL THEN layout WHEN ?1 = 'restore' THEN NULL ELSE aside END,
		aside_reset = CASE WHEN ?1 = 'reset' AND layout IS NOT NULL THEN reset WHEN ?1 = 'restore' THEN 0 ELSE aside_reset END
		WHERE workspace = ?3 RETURNING version`, string(h), layout, ws).Scan(&version); err != nil {
		return 0, 0, err
	}
	var id int64
	if h == aChange {
		var err error
		if id, err = keepChange(q, ws, version, rec); err != nil {
			return 0, 0, err
		}
	}
	var change any
	if id != 0 {
		change = id
	}
	_, err := q.Exec(`UPDATE office_layouts SET change = ?, by = ?, said = ?, at = ? WHERE workspace = ?`, change, rec.by, rec.said, rec.at, ws)
	return version, id, err
}

// keepChange lists rec as ws's change that made version, marking the change it undoes, and returns its id.
func keepChange(q db.Q, ws, version int64, rec record) (int64, error) {
	ops, _ := json.Marshal(rec.ops)
	touched, _ := json.Marshal(rec.touched)
	res, err := q.Exec("INSERT INTO office_changes(workspace, version, by, at, ops, touched, said, undoes, desk_upto) VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)",
		ws, version, rec.by, rec.at, string(ops), string(touched), rec.said, rec.undoes, rec.deskUpto)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil || rec.undoes == nil {
		return id, err
	}
	_, err = q.Exec("UPDATE office_changes SET undone_by = ? WHERE id = ?", id, *rec.undoes)
	return id, err
}

// made is a change as kept: who made it, the version it made, what each piece it touched was and became, the change that undid
// it (0: none), and its record's deskUpto.
type made struct {
	by       string
	version  int64
	touched  []Touch
	undone   int64
	deskUpto *int64
}

// kept is change id of ws.
func kept(q db.Q, ws, id int64) (made, error) {
	var m made
	var raw string
	var undone sql.NullInt64
	err := q.QueryRow("SELECT by, version, touched, undone_by, desk_upto FROM office_changes WHERE id = ? AND workspace = ?", id, ws).
		Scan(&m.by, &m.version, &raw, &undone, &m.deskUpto)
	if err != nil {
		return m, err
	}
	m.undone = undone.Int64
	return m, json.Unmarshal([]byte(raw), &m.touched)
}

// changes is ws's last limit changes, newest first (contract OfficeChange).
func changes(q db.Q, ws int64, limit int) ([]map[string]any, error) {
	rows, err := q.Query("SELECT id, version, by, at, ops, touched, said, undoes, undone_by FROM office_changes WHERE workspace = ? ORDER BY id DESC LIMIT ?",
		ws, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, version, at int64
		var by, ops, touched, said string
		var undoes, undone sql.NullInt64
		if err := rows.Scan(&id, &version, &by, &at, &ops, &touched, &said, &undoes, &undone); err != nil {
			return nil, err
		}
		var list []any
		_ = json.Unmarshal([]byte(ops), &list)
		out = append(out, map[string]any{"id": id, "version": version, "by": by, "at": time.Unix(at, 0).UTC().Format(time.RFC3339),
			"ops": list, "said": said, "pieces": piecesOf(touched), "undoes": nullable(undoes), "undone_by": nullable(undone)})
	}
	return out, rows.Err()
}

// piecesOf is each piece a change touched (raw, its touches as kept) with the kind it became, or was when it went. A desk whose seat
// alone moved up as another desk went is not one of them: it stands as it did.
func piecesOf(raw string) []map[string]any {
	var touched []Touch
	_ = json.Unmarshal([]byte(raw), &touched)
	out := []map[string]any{}
	for _, t := range touched {
		p := t.After
		if p == nil {
			p = t.Before
		}
		if p == nil || t.reseated() {
			continue
		}
		out = append(out, map[string]any{"id": t.ID, "kind": p.Kind})
	}
	return out
}

// reseated is whether the piece stands as it did but for its args, which hold a desk's seat.
func (t Touch) reseated() bool {
	if t.Before == nil || t.After == nil {
		return false
	}
	was := clonePiece(*t.Before)
	was.Args = t.After.Args
	return same(&was, t.After)
}

func nullable(n sql.NullInt64) any {
	if n.Valid {
		return n.Int64
	}
	return nil
}

// valid is why l does not hold together as an office, "" when it does.
func valid(l *Layout) string {
	finite := func(vs ...float64) bool {
		for _, v := range vs {
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 1000 {
				return false
			}
		}
		return true
	}
	rect := func(r Rect) bool { return finite(r.X0, r.Z0, r.X1, r.Z1) && r.X0 <= r.X1 && r.Z0 <= r.Z1 }
	switch {
	case l.V != 1:
		return fmt.Sprintf("layout.v is 1, not %d", l.V)
	case !finite(l.W, l.D, l.WallH, l.Entry[0], l.Entry[1]) || l.W <= 0 || l.D <= 0:
		return "layout.w and layout.d are a room's size in metres"
	case !rect(l.Floor) || !(Rect{l.Entry[0], l.Entry[1], l.Entry[0], l.Entry[1]}).within(Rect{0, 0, l.W, l.D}):
		return "layout.floor and layout.entry lie in the room"
	case len(l.Fixed) == 0 || !json.Valid(l.Fixed) || l.Fixed[0] != '[':
		return "layout.fixed is a list of blocks"
	}
	for _, r := range l.FixedSolid {
		if !rect(r) {
			return "layout.fixed_solid holds footprints"
		}
	}
	ids := map[string]bool{}
	for _, p := range l.Pieces {
		var n int
		switch {
		case p.ID == "" || ids[p.ID] || p.Kind == "":
			return "each piece has an id of its own and a kind"
		case !json.Valid(p.Args) || !strings.HasPrefix(string(p.Args), "{"):
			return p.ID + ": args is an object"
		case !rect(p.Bounds):
			return p.ID + ": bounds is a footprint"
		case p.Turn < 0 || p.Turn > 3 || (p.Turn == 0) != (p.Pivot == nil) || p.Pivot != nil && math.Abs(p.Pivot[0]-pivotOf(p.Bounds)[0])+math.Abs(p.Pivot[1]-pivotOf(p.Bounds)[1]) > eps:
			return p.ID + ": turn is 0 to 3, about the pivot under its bounds' centre, both left out unturned"
		}
		for _, r := range p.Solid {
			if !rect(r) {
				return p.ID + ": solid holds footprints"
			}
		}
		if _, err := fmt.Sscanf(p.ID, "p%d", &n); err == nil && n > l.Next {
			return "layout.next is below a piece's number"
		}
		ids[p.ID] = true
	}
	return ""
}
