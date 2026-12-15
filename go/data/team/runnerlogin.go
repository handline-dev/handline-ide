package team

import (
	"math/rand/v2"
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

// HasCredential is whether the account's folder holds a credential, from its file alone: no CLI is run, so a caller may ask often. False
// for a vendor that cannot say when its credential changed.
func (a Accounts) HasCredential(acct string) bool {
	dir, err := AccountConfigDir(a.Home, acct)
	return err == nil && readCredentialModified(AccountVendor(a.Home, acct), dir) != nil
}
