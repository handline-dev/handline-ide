package team

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/names"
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

// InvitePerson adds a person who is making their link (StateMakingLink), with no name. It is the first step of a person.
func InvitePerson(q PeopleQ, role string, now int64) (int64, error) {
	r, err := q.ExecContext(bg, "INSERT INTO people(display_name, role, created_at, join_state) VALUES('', ?, ?, ?)", role, now, StateMakingLink)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// ErrNoInvite is a person whose invite link cannot be made now: they joined, accepted, or were removed.
var ErrNoInvite = errors.New("no invite link for this person")

// BeginLink starts a link for person id: a person whose last link failed or ran out asks again, one who is making it or is invited
// (a link given again) goes on. It refuses (ErrNoInvite) any other state, and ErrNoPerson when there is none.
func BeginLink(q PeopleQ, id int64) error {
	state, err := StateOf(q, id)
	if err != nil {
		return err
	}
	switch state {
	case StateMakingLink, StateInvited:
		return nil
	case StateLinkFailed:
		_, err = StepPerson(q, id, EventTryAgain, Step{})
	case StateExpired:
		_, err = StepPerson(q, id, EventNewLink, Step{})
	default:
		return ErrNoInvite
	}
	return err
}

// LinkMade records that person id's link works until until (unix seconds). One whose last link failed or ran out takes the step to
// making it in the same write (BeginLink), so they are listed as they were until there is a link.
func LinkMade(db *sql.DB, id, until int64) error {
	tx, err := db.BeginTx(bg, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }() // after the commit it does nothing
	if err := BeginLink(tx, id); err != nil {
		return err
	}
	if _, err := StepPerson(tx, id, EventLinkMade, Step{Until: until}); err != nil {
		return err
	}
	// The invitation's time is the current link's issue time; before a link exists it is when the row was added.
	if _, err := tx.ExecContext(bg, "UPDATE people SET created_at = ? WHERE id = ?", time.Now().Unix(), id); err != nil {
		return err
	}
	return tx.Commit()
}

// Retake gives person id, whose invite link could not be made, to a new invite as role: they are making a link again.
func Retake(q PeopleQ, id int64, role string, now int64) error {
	if _, err := q.ExecContext(bg, "UPDATE people SET role = ?, created_at = ? WHERE id = ?", role, now, id); err != nil {
		return err
	}
	_, err := StepPerson(q, id, EventTryAgain, Step{})
	return err
}

// OpenInvites is the people whose invite can still be accepted, invited or expired by their time, with when it ends.
func OpenInvites(q PeopleQ) (map[int64]int64, error) {
	rows, err := q.QueryContext(bg, "SELECT id, COALESCE(invite_expires_at, 0) FROM people WHERE join_state = ?", StateInvited)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	open := map[int64]int64{}
	for rows.Next() {
		var id, until int64
		if err := rows.Scan(&id, &until); err != nil {
			return nil, err
		}
		open[id] = until
	}
	return open, rows.Err()
}

// InState is the people in a state.
func InState(q PeopleQ, state JoinState) ([]int64, error) {
	return db.Collect[int64](q.QueryContext(bg, "SELECT id FROM people WHERE join_state = ? ORDER BY id", state))(func(rows *sql.Rows) (int64, error) {
		var id int64
		return id, rows.Scan(&id)
	})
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

// RemovePerson takes person id off the board at now (EventRemove), which ends their invite; the row stays, so their past words still
// name them.
func RemovePerson(q PeopleQ, id, now int64) error {
	_, err := StepPerson(q, id, EventRemove, Step{Now: now})
	return err
}

// Removed is whether person id was removed, and the account server may still owe it; ErrNoPerson when there is no such row.
func Removed(q PeopleQ, id int64) (bool, error) {
	state, err := StateOf(q, id)
	return err == nil && !state.OnBoard(), err
}

// Join is person id's first device joining: they accept first if the daemon had not yet seen it, then join. One who has joined already
// stays; any other state refuses (ErrNoStep).
func Join(q PeopleQ, id int64) error {
	state, err := StateOf(q, id)
	if err != nil {
		return err
	}
	if state == StateInvited {
		if _, err := StepPerson(q, id, EventAccepted, Step{}); err != nil {
			return err
		}
		state = StateAccepted
	}
	if state == StateJoined {
		return nil
	}
	_, err = StepPerson(q, id, EventJoined, Step{})
	return err
}

// RemovalDue is whether person id, who is removing, is to be asked of the account server now, and otherwise when (unix seconds).
func RemovalDue(q PeopleQ, id, now int64) (due bool, at int64, err error) {
	var retry sql.NullInt64
	err = q.QueryRowContext(bg, "SELECT retry_at FROM people WHERE id = ? AND join_state = ?", id, StateRemoving).Scan(&retry)
	if errors.Is(err, sql.ErrNoRows) {
		return false, 0, nil
	}
	return retry.Int64 <= now, retry.Int64, err
}

// RemovedPeople is the id of each removed person.
func RemovedPeople(q PeopleQ) ([]int64, error) {
	return db.Collect[int64](q.QueryContext(bg, "SELECT id FROM people WHERE removed_at IS NOT NULL ORDER BY id"))(func(rows *sql.Rows) (int64, error) {
		var id int64
		return id, rows.Scan(&id)
	})
}

// NamePerson gives person id the display name name and a handle made from it: the name's ASCII letters and digits, else the local part
// of email (the sign-in's, read for this and not kept), else "person"; unique among people, agents, workspaces and the reserved words,
// with a number on a clash. A handle that is still the one name makes is kept.
func NamePerson(tx *sql.Tx, id int64, name, email string) (string, error) {
	return namePerson(tx, id, name, email)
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
