package team

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/sqltext"
)

// PeopleQ is what the people statements run on: a *sql.DB or a *sql.Tx.
type PeopleQ interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

var bg = context.Background()

// ErrNoPerson is a person who is not on the board, or was removed.
var ErrNoPerson = errors.New("no such person")

// InvitePerson reserves an invitee with no name. The link has no expiry until the account server issues it.
func InvitePerson(q PeopleQ, role string, now int64) (int64, error) {
	r, err := q.ExecContext(bg, "INSERT INTO people(display_name, role, created_at, invite_expires_at) VALUES('', ?, ?, 0)", role, now)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// Invited is whether person id is invited and has not joined, nor been removed.
func Invited(q PeopleQ, id int64) (bool, error) {
	invited, err := personIs(q, id, "invite_expires_at IS NOT NULL AND removed_at IS NULL")
	if errors.Is(err, ErrNoPerson) {
		return false, nil
	}
	return invited, err
}

// UnjoinedInvites lists invite rows that had yet to expire at since and have neither joined nor been removed.
func UnjoinedInvites(q PeopleQ, since int64) ([]int64, error) {
	rows, err := q.QueryContext(bg, "SELECT id FROM people WHERE invite_expires_at > 0 AND invite_expires_at >= ? AND removed_at IS NULL", since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// personIs is whether cond holds of person id's row; ErrNoPerson when there is none.
func personIs(q PeopleQ, id int64, cond sqltext.SQL) (bool, error) {
	var is bool
	err := q.QueryRowContext(bg, string("SELECT "+cond+" FROM people WHERE id = ?"), id).Scan(&is)
	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrNoPerson
	}
	return is, err
}

// KeepInviteExpiry keeps when person id's invite expires, while they are still invited.
func KeepInviteExpiry(q PeopleQ, id, expires int64) error {
	_, err := q.ExecContext(bg, "UPDATE people SET invite_expires_at = ? WHERE id = ? AND invite_expires_at IS NOT NULL", expires, id)
	return err
}

// Named is person id's display name and handle ("" before they named themself).
func Named(q PeopleQ, id int64) (name, handle string, err error) {
	var h sql.NullString
	err = q.QueryRowContext(bg, "SELECT display_name, handle FROM people WHERE id = ?", id).Scan(&name, &h)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNoPerson
	}
	return name, h.String, err
}

// Role is the role of person id, who has not been removed; ErrNoPerson otherwise.
func Role(q PeopleQ, id int64) (string, error) {
	var role string
	err := q.QueryRowContext(bg, "SELECT role FROM people WHERE id = ? AND removed_at IS NULL", id).Scan(&role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoPerson
	}
	return role, err
}

// OtherOwners is how many owners there are besides person id, removed ones not counted.
func OtherOwners(q PeopleQ, id int64) (int, error) {
	var n int
	err := q.QueryRowContext(bg, "SELECT COUNT(*) FROM people WHERE role = 'owner' AND removed_at IS NULL AND id != ?", id).Scan(&n)
	return n, err
}

// Roles is every person on the board by key, each "owner" when they are an owner who has not been removed, else "member".
func Roles(q PeopleQ) (map[string]string, error) {
	rs, err := q.QueryContext(bg, "SELECT 'p' || id, CASE WHEN role = 'owner' AND removed_at IS NULL THEN 'owner' ELSE 'member' END FROM people")
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	roles := map[string]string{}
	for rs.Next() {
		var key, role string
		if err := rs.Scan(&key, &role); err != nil {
			return nil, err
		}
		roles[key] = role
	}
	if err := rs.Err(); err != nil {
		return nil, err
	}
	return roles, nil
}

// SetRole gives person id role.
func SetRole(q PeopleQ, id int64, role string) error {
	_, err := q.ExecContext(bg, "UPDATE people SET role = ? WHERE id = ?", role, id)
	return err
}

// SetPersonLook keeps look as person id's (Look.Text); "" clears it.
func SetPersonLook(q PeopleQ, id int64, look string) error {
	_, err := q.ExecContext(bg, "UPDATE people SET look = NULLIF(?, '') WHERE id = ?", look, id)
	return err
}

// PersonLook reads the person's current look. An unset or obsolete look is nil.
func PersonLook(q PeopleQ, id int64) (*Look, error) {
	var text string
	if err := q.QueryRowContext(bg, "SELECT COALESCE(look, '') FROM people WHERE id = ?", id).Scan(&text); err != nil {
		return nil, err
	}
	if look, ok := ParsePersonLook(text); ok {
		return &look, nil
	}
	return nil, nil
}

// RemovePerson marks person id removed at now, which ends their invite; the row stays, so their past words still name them.
func RemovePerson(q PeopleQ, id, now int64) error {
	_, err := q.ExecContext(bg, "UPDATE people SET removed_at = ?, invite_expires_at = NULL WHERE id = ?", now, id)
	return err
}

// Removed is whether person id was removed; ErrNoPerson when there is no such row.
func Removed(q PeopleQ, id int64) (bool, error) { return personIs(q, id, "removed_at IS NOT NULL") }

// RemovedPeople is the id of each removed person.
func RemovedPeople(q PeopleQ) ([]int64, error) {
	return db.Collect[int64](q.QueryContext(bg, "SELECT id FROM people WHERE removed_at IS NOT NULL ORDER BY id"))(func(rows *sql.Rows) (int64, error) {
		var id int64
		return id, rows.Scan(&id)
	})
}

// NamePerson gives person id the display name name and a handle made from it: the name's ASCII letters and digits, else the local part
// of email (the sign-in's, read for this and not kept), else "person"; unique among people, agents, workspaces and the reserved words,
// with a number on a clash. A handle that is still the one name makes is kept. It ends the person's invite.
func NamePerson(tx *sql.Tx, id int64, name, email string) (string, error) {
	handle, err := namePerson(tx, id, name, email)
	if err != nil {
		return "", err
	}
	return handle, EndInvite(tx, id)
}

// NameInvitee gives an invitee a profile while they wait to join on their first device.
func NameInvitee(tx *sql.Tx, id int64, name, email string) error {
	_, handle, err := Named(tx, id)
	if err != nil || handle != "" {
		return err
	}
	_, err = namePerson(tx, id, name, email)
	return err
}

// EndInvite marks the end of a person's invitation on the board.
func EndInvite(tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(bg, "UPDATE people SET invite_expires_at = NULL WHERE id = ?", id)
	return err
}

func namePerson(tx *sql.Tx, id int64, name, email string) (string, error) {
	base := names.From(name)
	if base == "" {
		local, _, _ := strings.Cut(email, "@")
		base = names.From(local)
	}
	if base == "" {
		base = "person"
	}
	_, handle, err := Named(tx, id)
	if err != nil {
		return "", err
	}
	if !handleOf(handle, base) {
		// The old handle is let go first, so a name that makes it again keeps it.
		if _, err := tx.ExecContext(bg, "UPDATE people SET handle = NULL WHERE id = ?", id); err != nil {
			return "", err
		}
		if handle, err = names.Free(tx, names.Handle, 0, base); err != nil {
			return "", err
		}
	}
	if _, err := tx.ExecContext(bg, "UPDATE people SET display_name = ?, handle = ? WHERE id = ?", name, handle, id); err != nil {
		return "", err
	}
	return handle, nil
}

// handleOf is whether handle is base, or base numbered as names.Free numbers a clash.
func handleOf(handle, base string) bool {
	if handle == base {
		return true
	}
	i := strings.LastIndex(handle, "-")
	if i <= 0 || i == len(handle)-1 || strings.Trim(handle[i+1:], "0123456789") != "" {
		return false
	}
	stem := handle[:i]
	return stem == base || len(base) > i && strings.HasPrefix(base, stem) && len(handle) >= 31 // base cut to fit the number
}

// TurnsTo gives owner the top turn removed holds on each open task, to decide: the task keeps its person.
func TurnsTo(tx *sql.Tx, removed, owner string) error {
	tids, err := db.Collect[int64](tx.QueryContext(bg, `SELECT u.task_id FROM task_turns u JOIN tasks t ON t.id = u.task_id
		WHERE u.agent = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL
		AND u.pos = (SELECT MAX(pos) FROM task_turns WHERE task_id = u.task_id)`, removed))(func(rows *sql.Rows) (int64, error) {
		var tid int64
		return tid, rows.Scan(&tid)
	})
	if err != nil {
		return err
	}
	for _, tid := range tids {
		if _, err := db.ReplaceTopTurn(tx, tid, owner); err != nil {
			return err
		}
	}
	return nil
}

// JoinedDevice is the device of person that joined as acct, its id at the account server; "" for none.
func JoinedDevice(q PeopleQ, acct, person string) (string, error) {
	var id string
	err := q.QueryRowContext(bg, "SELECT id FROM devices WHERE account_device = ? AND person = ? ORDER BY seq DESC LIMIT 1", acct, person).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return id, err
}
