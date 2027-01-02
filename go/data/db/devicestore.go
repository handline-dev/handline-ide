package db

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
)

// DeviceStore is devices.Store in the daemon's database: the devices table and, with it, the nodes rows of the machines they lend.
// Revoking a device deletes its row, and its push token with it.
type DeviceStore struct {
	DB *sql.DB
	// ReplacedRegistration is called after the write commits if it removed an account registration from the pairing.
	ReplacedRegistration func(device, accountDevice string)
}

var (
	_ devices.Store    = DeviceStore{}
	_ devices.OwnStore = DeviceStore{}
)

// AddReplacing is Add that also deletes replaces, in the same write, when it is a device of the new one's person that is no machine's:
// the client paired again, so its old token dies as the new one is made, and its notice switches stay. Any other id is left as it is; replaced says whether it went.
func (s DeviceStore) AddReplacing(d devices.Device, tokenHash, replaces string) (replaced bool, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	person, err := devicePerson(tx, d.Person)
	if err != nil {
		return false, err
	}
	if _, err = tx.ExecContext(context.Background(), "INSERT INTO devices(id, person, name, token_hash, created, last_seen, address, kind, enc_pub, account_device) VALUES(?,?,?,?,?,NULL,NULLIF(?,''),NULLIF(?,''),NULLIF(?,''),NULLIF(?,''))",
		d.ID, person, d.Name, tokenHash, d.Created, d.Address, d.Kind, d.EncPub, d.AccountDevice); err != nil {
		return false, err
	}
	if d.Node != "" {
		var has int
		var machine string
		if d.AccountDevice != "" {
			machine = d.Machine
		}
		if err := tx.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM nodes WHERE id = ? OR machine = NULLIF(?, '')", d.Node, machine).Scan(&has); err != nil {
			return false, err
		}
		if has > 0 {
			return false, devices.ErrAlreadyJoined
		}
		k, pid, _ := actor.Parse(person)
		if k != actor.Person {
			return false, fmt.Errorf("the device's person %q is no person's key", person)
		}
		if _, err := tx.ExecContext(context.Background(), "INSERT INTO nodes(id, person, joined_at, device, machine) VALUES(?, ?, ?, ?, NULLIF(?, ''))",
			d.Node, pid, d.Created, d.ID, d.Machine); err != nil {
			return false, err
		}
	}
	// Only another plain device of the same person goes: a machine's (a nodes row, the master's own among them) never does.
	var accountDevice string
	if replaces != "" && replaces != d.ID {
		if _, err := tx.ExecContext(context.Background(), `UPDATE devices SET (`+noticeColumns+`) = (SELECT `+noticeColumns+` FROM devices WHERE id = ?)
			WHERE id = ? AND EXISTS (SELECT 1 FROM devices WHERE id = ? AND person = ?)`, replaces, d.ID, replaces, person); err != nil {
			return false, err
		}
		err := tx.QueryRowContext(context.Background(), `DELETE FROM devices WHERE id = ? AND person = ?
			AND NOT EXISTS (SELECT 1 FROM nodes WHERE nodes.device = devices.id)
			RETURNING COALESCE(account_device, '')`, replaces, person).Scan(&accountDevice)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return false, err
		}
		replaced = err == nil
	}
	if err := clearDeviceRemovals(tx, d, person, replaces); err != nil {
		return false, err
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	// An invite rejoin can keep the same account registration under its new local pairing.
	if accountDevice != "" && accountDevice != d.AccountDevice && s.ReplacedRegistration != nil {
		s.ReplacedRegistration(replaces, accountDevice)
	}
	return replaced, nil
}

// devicePerson is the person key a device redeemed with that person's code is stored under: the owner's for "", devices.ErrNoPerson for a person
// removed since the code was made.
func devicePerson(tx *sql.Tx, person string) (string, error) {
	if person == "" {
		return actor.Owner(tx)
	}
	if k, pid, _ := actor.Parse(person); k == actor.Person {
		var here int
		if err := tx.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM people WHERE id = ? AND removed_at IS NULL", pid).Scan(&here); err != nil {
			return "", err
		}
		if here == 0 {
			return "", devices.ErrNoPerson
		}
	}
	return person, nil
}

// Rejoin is a machine of d.Person's joining again: the node with d.Node's id (when its machine is d.Machine or unknown), else the one
// d.Machine names, keeps its id and its device, which takes tokenHash, d's kind and address, and is On. The master's own node,
// self, is never one. Its name stays the one it has: the computer's name is taken at the first join only. found is false when d.Person
// has no such machine.
func (s DeviceStore) Rejoin(d devices.Device, tokenHash, self string) (devices.Device, bool, error) {
	ctx := context.Background()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return devices.Device{}, false, err
	}
	defer func() { _ = tx.Rollback() }()
	person, err := devicePerson(tx, d.Person)
	if err != nil {
		return devices.Device{}, false, err
	}
	var node, device string
	err = tx.QueryRowContext(ctx, `SELECT n.id, n.device FROM nodes n JOIN devices d ON d.id = n.device
		WHERE d.person = ? AND n.id <> ?
		AND (? = '' OR (d.id = ? AND n.id = ? AND d.last_seen IS NULL AND d.enc_pub = ?))
		AND (? = '' OR ? <> '' OR d.account_device = ?)
		AND (n.id = ? AND (n.machine IS NULL OR ? = '' OR n.machine = ?) OR n.machine = NULLIF(?, '')) ORDER BY n.id = ? DESC LIMIT 1`,
		person, self, d.RecoverDevice, d.RecoverDevice, d.Node, d.EncPub, d.AccountDevice, d.RecoverDevice, d.AccountDevice,
		d.Node, d.Machine, d.Machine, d.Machine, d.Node).Scan(&node, &device)
	if errors.Is(err, sql.ErrNoRows) {
		return devices.Device{}, false, nil
	} else if err != nil {
		return devices.Device{}, false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE devices SET token_hash = ?, kind = NULLIF(?, ''), address = NULLIF(?, '') WHERE id = ?",
		tokenHash, d.Kind, d.Address, device); err != nil {
		return devices.Device{}, false, err
	}
	if d.AccountDevice != "" {
		if _, err := tx.ExecContext(ctx, "UPDATE devices SET account_device = ?, enc_pub = ? WHERE id = ?", d.AccountDevice, d.EncPub, device); err != nil {
			return devices.Device{}, false, err
		}
	}
	if _, err := tx.ExecContext(ctx, "UPDATE nodes SET machine = COALESCE(NULLIF(?, ''), machine) WHERE id = ?",
		d.Machine, node); err != nil {
		return devices.Device{}, false, err
	}
	got, err := scanDevice(tx.QueryRowContext(ctx, "SELECT "+deviceColumns+deviceFrom+" WHERE d.id = ?", device))
	if err != nil {
		return devices.Device{}, false, err
	}
	if err := clearDeviceRemovals(tx, d, person, device); err != nil {
		return devices.Device{}, false, err
	}
	return got, true, tx.Commit()
}

// deviceColumns is a device with its node's id, from devices LEFT JOIN nodes.
const deviceColumns = "d.id, d.name, d.created, d.last_seen, d.push_platform, d.push_token, d.push_sandbox, COALESCE(d.address, ''), " +
	"COALESCE(d.kind, ''), COALESCE(d.client, ''), d.person, COALESCE(n.id, ''), " +
	"COALESCE((SELECT role FROM people WHERE 'p' || people.id = d.person), ''), COALESCE(d.enc_pub, ''), d.token_hash, d.notice_replies, d.notice_level, d.notice_kinds, d.notice_every, d.notice_quiet_days, d.notice_quiet_on, " +
	"d.notice_quiet_from, d.notice_quiet_to, d.notice_tz, d.notice_told_until, d.push_seal_pub"

const deviceFrom = " FROM devices d LEFT JOIN nodes n ON n.device = d.id"

func scanDevice(r scanner) (devices.Device, error) {
	var d devices.Device
	var seen, sandbox sql.NullInt64
	var platform, token sql.NullString
	var kinds, days, sealPub string
	n := &d.Notices
	if err := r.Scan(&d.ID, &d.Name, &d.Created, &seen, &platform, &token, &sandbox, &d.Address, &d.Kind, &d.Client, &d.Person, &d.Node, &d.Role,
		&d.EncPub, &d.TokenHash, &n.Replies, &n.Level, &kinds, &n.Every, &days, &n.QuietHours.On, &n.QuietHours.From, &n.QuietHours.To, &n.TZ,
		&n.ToldUntil, &sealPub); err != nil {
		return devices.Device{}, err
	}
	n.Kinds = splitList(kinds)
	for _, day := range splitList(days) {
		if v, err := strconv.Atoi(day); err == nil {
			n.QuietDays = append(n.QuietDays, v)
		}
	}
	if seen.Valid {
		d.LastSeen = &seen.Int64
	}
	if token.String != "" {
		d.Push = &devices.Push{Platform: platform.String, Token: token.String, Sandbox: sandbox.Int64 != 0, SealPub: sealPub}
	}
	return d, nil
}

func (s DeviceStore) ByTokenHash(hash string) (devices.Device, bool, error) {
	d, err := scanDevice(s.DB.QueryRowContext(context.Background(), "SELECT "+deviceColumns+deviceFrom+" WHERE d.token_hash = ?", hash))
	if err == sql.ErrNoRows {
		return devices.Device{}, false, nil
	}
	return d, err == nil, err
}

func (s DeviceStore) Delete(id string) (bool, error) {
	r, err := s.DB.Exec("DELETE FROM devices WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func (s DeviceStore) List() ([]devices.Device, error) {
	rows, err := s.DB.QueryContext(context.Background(), "SELECT "+deviceColumns+deviceFrom+" ORDER BY d.created, d.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []devices.Device{}
	for rows.Next() {
		d, err := scanDevice(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s DeviceStore) Touch(id string, ts int64) error {
	_, err := s.DB.Exec("UPDATE devices SET last_seen = ? WHERE id = ?", ts, id)
	return err
}

func (s DeviceStore) SetClient(id, client string) error {
	_, err := s.DB.Exec("UPDATE devices SET client = ? WHERE id = ?", client, id)
	return err
}

// SetNode changes the device's node row while the device is person's; false when it is not, or has none.
func (s DeviceStore) SetNode(id, person string, n devices.NodeSet) (bool, error) {
	var cpuSet, cpu, shareSet, share, ownSet, own any = 0, nil, 0, nil, 0, nil
	if n.Share != nil {
		shareSet = 1
		if *n.Share != "" {
			share = *n.Share
		}
	}
	if n.OwnTasks != nil {
		ownSet = 1
		if *n.OwnTasks != "" {
			own = *n.OwnTasks
		}
	}
	if n.CPULimit != nil {
		cpuSet = 1
		if *n.CPULimit > 0 {
			cpu = *n.CPULimit
		}
	}
	ctx := context.Background()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if n.OwnTasks != nil { // a pick of any mode, a reset included, ends the person's Solo on another device
		_, err = tx.ExecContext(ctx, `UPDATE nodes SET own_tasks = NULL WHERE own_tasks = 'solo' AND device != ?
			AND device IN (SELECT id FROM devices WHERE person = ?)
			AND EXISTS (SELECT 1 FROM nodes WHERE device = ? AND device IN (SELECT id FROM devices WHERE person = ?))`, id, person, id, person)
		if err != nil {
			return false, err
		}
	}
	r, err := tx.ExecContext(ctx, `UPDATE nodes SET cellular_limit = COALESCE(?, cellular_limit), cpu_limit_pct = CASE WHEN ? THEN ? ELSE cpu_limit_pct END,
		share = CASE WHEN ? THEN ? ELSE share END,
		person = CASE WHEN ? = 'solo' AND person IS NULL THEN (SELECT id FROM people WHERE 'p' || id = ?) ELSE person END,
		own_tasks = CASE WHEN ? THEN ? ELSE own_tasks END
		WHERE device = ? AND device IN (SELECT id FROM devices WHERE person = ?)`, n.CellularLimit, cpuSet, cpu, shareSet, share, own, person, ownSet, own, id, person)
	if err != nil {
		return false, err
	}
	k, err := r.RowsAffected()
	if err != nil {
		return false, err
	}
	return k > 0, tx.Commit()
}

// Rename gives device id name; devices.ErrNameTaken when another device has it, as letters go regardless of case. false when there is no
// such device.
func (s DeviceStore) Rename(id, name string) (bool, error) {
	found, taken, err := renameDevice(s.DB, id, name)
	if taken {
		return false, devices.ErrNameTaken
	}
	return found, err
}

// KeepOwn is devices.OwnStore's: the node row of d.Node names its device.
func (s DeviceStore) KeepOwn(d devices.Device, keptHash, tokenHash string) (device string, kept bool, err error) {
	ctx := context.Background()
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()
	var dev sql.NullString
	var person sql.NullInt64
	if err := tx.QueryRowContext(ctx, "SELECT device, person FROM nodes WHERE id = ?", d.Node).Scan(&dev, &person); err != nil {
		return "", false, err
	}
	if !person.Valid {
		return "", false, errors.New("the main computer's node row names no person")
	}
	if dev.Valid && keptHash != "" {
		var n int
		if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM devices WHERE id = ? AND token_hash = ?", dev.String, keptHash).Scan(&n); err != nil {
			return "", false, err
		}
		if n > 0 {
			return dev.String, true, nil
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO devices(id, person, name, token_hash, created, kind)
		VALUES(?, 'p' || ?, COALESCE((SELECT name FROM devices WHERE id = ?), ?), ?, ?, ?)`, // a new token keeps the name it had
		d.ID, person.Int64, dev.String, d.Name, tokenHash, d.Created, d.Kind); err != nil {
		return "", false, err
	}
	if _, err := tx.ExecContext(ctx, "UPDATE nodes SET device = ? WHERE id = ?", d.ID, d.Node); err != nil {
		return "", false, err
	}
	if dev.Valid { // the old one's token is lost: nothing can use it
		if _, err := tx.ExecContext(ctx, "DELETE FROM devices WHERE id = ?", dev.String); err != nil {
			return "", false, err
		}
	}
	return d.ID, false, tx.Commit()
}

func (s DeviceStore) SetPush(id string, p devices.Push) (bool, error) {
	// Each call replaces the key the one before gave: a call without one selects the X25519 seal.
	r, err := s.DB.ExecContext(context.Background(), "UPDATE devices SET push_platform = ?, push_token = ?, push_sandbox = ?, push_seal_pub = ? WHERE id = ?",
		p.Platform, p.Token, p.Sandbox, p.SealPub, id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func (s DeviceStore) SetEncPub(id, encPub string) error {
	_, err := s.DB.ExecContext(context.Background(), "UPDATE devices SET enc_pub = ? WHERE id = ?", encPub, id)
	return err
}

// noticeColumns are a device's notice settings, all but the time it has been told up to.
const noticeColumns = "notice_replies, notice_level, notice_kinds, notice_every, notice_quiet_days, notice_quiet_on, notice_quiet_from, notice_quiet_to, notice_tz"

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

// SetNotices keeps the phone's notice settings; the time it has been told up to is SetToldUntil's.
func (s DeviceStore) SetNotices(id string, n devices.Notices) (bool, error) {
	days := make([]string, len(n.QuietDays))
	for i, d := range n.QuietDays {
		days[i] = strconv.Itoa(d)
	}
	r, err := s.DB.ExecContext(context.Background(), "UPDATE devices SET notice_replies = ?, notice_level = ?, notice_kinds = ?, notice_every = ?, "+
		"notice_quiet_days = ?, notice_quiet_on = ?, notice_quiet_from = ?, notice_quiet_to = ?, notice_tz = ? WHERE id = ?",
		n.Replies, n.Level, strings.Join(n.Kinds, ","), n.Every, strings.Join(days, ","), n.QuietHours.On, n.QuietHours.From, n.QuietHours.To, n.TZ, id)
	if err != nil {
		return false, err
	}
	k, err := r.RowsAffected()
	return k > 0, err
}

// SetToldUntil moves the time up to which the phone has been told, never back.
func (s DeviceStore) SetToldUntil(id string, until int64) error {
	_, err := s.DB.ExecContext(context.Background(), "UPDATE devices SET notice_told_until = ? WHERE id = ? AND notice_told_until < ?", until, id, until)
	return err
}

func (s DeviceStore) DropPush(id, token string) error {
	_, err := s.DB.ExecContext(context.Background(), "UPDATE devices SET push_platform = NULL, push_token = NULL, push_sandbox = NULL, push_seal_pub = '' WHERE id = ? AND push_token = ?", id, token)
	return err
}
