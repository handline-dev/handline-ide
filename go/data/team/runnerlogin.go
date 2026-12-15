package team

import (
	"database/sql"
	"math/rand/v2"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// loginMark, with a node id, "/" and an account's key after it, is the cursor holding the number its login folder there is named with.
const loginMark = "runner_login:"

// LoginFolder is the folder that account, of another vendor than Claude, is logged in to on the machine node; "" for none begun there.
// No email tells whose login such a folder holds, so it is one account's alone: named after the account and a number the board made at
// random, it is never shared with an account added later under the name, with a folder of the machine's own, or with another master.
func LoginFolder(q db.Q, node, account string) (string, error) {
	key, err := paths.AccountKeyIn(q, account)
	if err != nil || key == "" {
		return "", err
	}
	n, err := db.Cursor(q, loginMark+node+"/"+key)
	if err != nil || n == 0 {
		return "", err
	}
	return account + "-" + strconv.FormatInt(n, 10), nil
}

// NewLoginFolder is LoginFolder, named when there is none yet; "" when the board has no such account.
func NewLoginFolder(q db.Q, node, account string) (string, error) {
	key, err := paths.AccountKeyIn(q, account)
	if err != nil || key == "" {
		return "", err
	}
	if err := db.SetCursorIfNone(q, loginMark+node+"/"+key, 1+rand.Int64N(1<<40), db.Now()); err != nil {
		return "", err
	}
	return LoginFolder(q, node, account)
}

// AccountOfLoginFolder is the account whose LoginFolder on node folder is, "" for none.
func AccountOfLoginFolder(q db.Q, node, folder string) (string, error) {
	i := strings.LastIndex(folder, "-")
	if i < 1 {
		return "", nil
	}
	if its, err := LoginFolder(q, node, folder[:i]); err != nil || its != folder {
		return "", err
	}
	return folder[:i], nil
}

// leftMark, with a node id, "/" and an account folder's name after it, is the cursor of a login a removed account left on that machine.
const leftMark = "runner_logout:"

// LogoutsLeft is the account folders on node whose login an account removed left there, to be logged out.
func LogoutsLeft(q db.Q, node string) ([]string, error) {
	marks, err := db.CursorsWithPrefix(q, leftMark+node+"/")
	if err != nil {
		return nil, err
	}
	var out []string
	for mark := range marks {
		out = append(out, strings.TrimPrefix(mark, leftMark+node+"/"))
	}
	slices.Sort(out)
	return out, nil
}

// LoggedOutThere takes folder on node out of LogoutsLeft.
func LoggedOutThere(q db.Q, node, folder string) error {
	return db.ClearCursor(q, leftMark+node+"/"+folder)
}

// HasCredential is whether the account's folder holds a credential, from its file alone: no CLI is run, so a caller may ask often. False
// for a vendor that cannot say when its credential changed.
func (a Accounts) HasCredential(acct string) bool {
	dir, err := AccountConfigDir(a.Home, acct)
	return err == nil && readCredentialModified(AccountVendor(a.Home, acct), dir) != nil
}

// keptLogins, with a node id after it, is the meta name of the keys of the accounts logged in on that machine, as its last heartbeat told.
const keptLogins = "runner_logins:"

// KeepRunnerLogins keeps accts, account keys, as the ones logged in on node, writing only when they changed.
func KeepRunnerLogins(q db.Q, node string, accts []string) error {
	slices.Sort(accts)
	now := strings.Join(accts, " ")
	if was, _, err := db.Meta(q, keptLogins+node); err != nil || was == now {
		return err
	}
	return db.SetMeta(q, keptLogins+node, now)
}

// RunnerLogins is, by machine of the cluster but self, the keys of the accounts KeepRunnerLogins kept for it, nil for none. One whose
// device was revoked, or whose person was removed, is not in it.
func RunnerLogins(q db.Q, self string) (map[string][]string, error) {
	rows, err := q.Query("SELECT n.id, m.value FROM nodes n JOIN devices d ON d.id = n.device LEFT JOIN people p ON p.id = n.person "+
		"LEFT JOIN meta m ON m.name = ? || n.id WHERE n.id != ? AND p.removed_at IS NULL", keptLogins, self)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string][]string{}
	for rows.Next() {
		var node string
		var accts sql.NullString
		if err := rows.Scan(&node, &accts); err != nil {
			return nil, err
		}
		out[node] = strings.Fields(accts.String)
	}
	return out, rows.Err()
}
