package devices

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/handline/handline/go/kit/actor"
)

// SQLStore keeps devices in the daemon's database, in the devices table. Revoking a device deletes its row, and its push token with it.
type SQLStore struct{ DB *sql.DB }

// Add stores a paired device as d.Person's, the owner's when it names none. A device with a node makes that machine's node row, On,
// in the same write; a node id the master already has is ErrAlreadyJoined.
func (s SQLStore) Add(d Device, tokenHash string) error {
	_, err := s.AddReplacing(d, tokenHash, "")
	return err
}

// AddReplacing is Add that also deletes replaces, in the same write, when it is a device of the new one's person that is no machine's:
// the client paired again, so its old token dies as the new one is made. Any other id is left as it is; replaced says whether it went.
func (s SQLStore) AddReplacing(d Device, tokenHash, replaces string) (replaced bool, err error) {
	tx, err := s.DB.Begin()
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	person := d.Person
	if person == "" {
		if person, err = actor.Owner(tx); err != nil {
			return false, err
		}
	} else if k, pid, _ := actor.Parse(person); k == actor.Person {
		var here int
		if err := tx.QueryRow("SELECT COUNT(*) FROM people WHERE id = ? AND removed_at IS NULL", pid).Scan(&here); err != nil {
			return false, err
		}
		if here == 0 { // removed since the code was made
			return false, ErrNoPerson
		}
	}
	if _, err = tx.Exec("INSERT INTO devices(id, person, name, token_hash, created, last_seen, address, kind) VALUES(?,?,?,?,?,NULL,NULLIF(?,''),NULLIF(?,''))",
		d.ID, person, d.Name, tokenHash, d.Created, d.Address, d.Kind); err != nil {
		return false, err
	}
	if d.Node != "" {
		var has int
		if err := tx.QueryRow("SELECT COUNT(*) FROM nodes WHERE id = ?", d.Node).Scan(&has); err != nil {
			return false, err
		}
		if has > 0 {
			return false, ErrAlreadyJoined
		}
		k, pid, _ := actor.Parse(person)
		if k != actor.Person {
			return false, fmt.Errorf("the device's person %q is no person's key", person)
		}
		if _, err := tx.ExecContext(context.Background(), "INSERT INTO nodes(id, person, name, joined_at, device, working) VALUES(?, ?, ?, ?, ?, 1)",
			d.Node, pid, d.Name, d.Created, d.ID); err != nil {
			return false, err
		}
	}
	// Only another plain device of the same person goes: a machine's (a nodes row, the master's own among them) never does, so this needs
	// neither Manager.Revoke's own-machine guard nor its BeforeRevoke, which are about machines.
	if replaces != "" && replaces != d.ID {
		r, err := tx.Exec("DELETE FROM devices WHERE id = ? AND person = ? AND NOT EXISTS (SELECT 1 FROM nodes WHERE nodes.device = devices.id)",
			replaces, person)
		if err != nil {
			return false, err
		}
		n, _ := r.RowsAffected()
		replaced = n > 0
	}
	return replaced, tx.Commit()
}

// columns is a device with its node's id and switch, from devices LEFT JOIN nodes.
const columns = "d.id, d.name, d.created, d.last_seen, d.push_platform, d.push_token, d.push_sandbox, COALESCE(d.address, ''), " +
	"COALESCE(d.kind, ''), COALESCE(d.client, ''), d.person, COALESCE(n.id, ''), COALESCE(n.working, 0), " +
	"COALESCE((SELECT role FROM people WHERE 'p' || people.id = d.person), '')"

const from = " FROM devices d LEFT JOIN nodes n ON n.device = d.id"

type scanner interface{ Scan(dest ...any) error }

func scan(r scanner) (Device, error) {
	var d Device
	var seen, sandbox sql.NullInt64
	var platform, token sql.NullString
	if err := r.Scan(&d.ID, &d.Name, &d.Created, &seen, &platform, &token, &sandbox, &d.Address, &d.Kind, &d.Client, &d.Person, &d.Node, &d.On, &d.Role); err != nil {
		return Device{}, err
	}
	if seen.Valid {
		d.LastSeen = &seen.Int64
	}
	if token.String != "" {
		d.Push = &Push{Platform: platform.String, Token: token.String, Sandbox: sandbox.Int64 != 0}
	}
	return d, nil
}

func (s SQLStore) ByTokenHash(hash string) (Device, bool, error) {
	d, err := scan(s.DB.QueryRow("SELECT "+columns+from+" WHERE d.token_hash = ?", hash))
	if err == sql.ErrNoRows {
		return Device{}, false, nil
	}
	return d, err == nil, err
}

func (s SQLStore) Delete(id string) (bool, error) {
	r, err := s.DB.Exec("DELETE FROM devices WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func (s SQLStore) List() ([]Device, error) {
	rows, err := s.DB.Query("SELECT " + columns + from + " ORDER BY d.created, d.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Device{}
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s SQLStore) Touch(id string, ts int64) error {
	_, err := s.DB.Exec("UPDATE devices SET last_seen = ? WHERE id = ?", ts, id)
	return err
}

func (s SQLStore) SetClient(id, client string) error {
	_, err := s.DB.Exec("UPDATE devices SET client = ? WHERE id = ?", client, id)
	return err
}

// SetNode changes the device's node row while the device is person's; false when it is not, or has none.
func (s SQLStore) SetNode(id, person string, n NodeSet) (bool, error) {
	var on, memSet, mem any = nil, 0, nil
	if n.On != nil {
		on = *n.On
	}
	if n.MemoryMaxGB != nil {
		memSet = 1
		if *n.MemoryMaxGB > 0 {
			mem = *n.MemoryMaxGB
		}
	}
	r, err := s.DB.ExecContext(context.Background(), `UPDATE nodes SET working = COALESCE(?, working), memory_max_gb = CASE WHEN ? THEN ? ELSE memory_max_gb END
		WHERE device = ? AND device IN (SELECT id FROM devices WHERE person = ?)`, on, memSet, mem, id, person)
	if err != nil {
		return false, err
	}
	k, err := r.RowsAffected()
	return k > 0, err
}

func (s SQLStore) SetPush(id string, p Push) (bool, error) {
	r, err := s.DB.Exec("UPDATE devices SET push_platform = ?, push_token = ?, push_sandbox = ? WHERE id = ?", p.Platform, p.Token, p.Sandbox, id)
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func (s SQLStore) DropPush(id, token string) error {
	_, err := s.DB.Exec("UPDATE devices SET push_platform = NULL, push_token = NULL, push_sandbox = NULL WHERE id = ? AND push_token = ?", id, token)
	return err
}
