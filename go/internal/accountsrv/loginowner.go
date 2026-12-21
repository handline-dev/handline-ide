package accountsrv

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"

	"github.com/handline/handline/go/kit/protected"
)

const loginOwnerName = "login-owner"

// LoginOwnerKey identifies which Handline account may share local AI logins.
func LoginOwnerKey(email string) string {
	email = strings.ToLower(strings.TrimSpace(email))
	if email == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(email))
	return hex.EncodeToString(sum[:])
}

// LoginOwnerOf prefers this home's sign-in to the last key its main computer sent.
func LoginOwnerOf(home string) string {
	if account, ok := Load(home); ok && account.Email != "" {
		return LoginOwnerKey(account.Email)
	}
	key, _ := protected.New(home).Get(NS, loginOwnerName)
	return key
}

// KeepLoginOwner keeps the main computer's key across starts. An empty key clears it.
func KeepLoginOwner(home, key string) error {
	store := protected.New(home)
	if key == "" {
		return store.Delete(NS, loginOwnerName)
	}
	raw, err := hex.DecodeString(key)
	if err != nil || len(raw) != sha256.Size {
		return nil
	}
	if old, ok := store.Get(NS, loginOwnerName); ok && old == key {
		return nil
	}
	if err := store.Ensure(NS); err != nil {
		return err
	}
	return store.Put(NS, loginOwnerName, key)
}
