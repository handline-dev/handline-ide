package accountsrv

import (
	"sync"
	"time"
)

// AuthorEvery is how long the author read from the account server is kept before it is read again.
const AuthorEvery = time.Minute

// OwnAuthor is the commit author of the Handline account this machine's app is signed in to: the typed one, else the default of its
// sign-in. false when no account is signed in or the server cannot be reached or names none.
func OwnAuthor(home string) (CommitAuthor, bool) {
	key, ok := LoadAppKey(home)
	if !ok {
		return CommitAuthor{}, false
	}
	account, err := Stored(home, key.Server, nil).AppAccount(key.Key)
	if err != nil {
		return CommitAuthor{}, false
	}
	return account.CommitAuthor()
}

// AuthorWatch keeps the last OwnAuthor of home, read again in the background once it is AuthorEvery old, so a caller that must not
// wait on the network (a heartbeat) takes what was last read.
type AuthorWatch struct {
	Home string

	mu      sync.Mutex
	at      time.Time
	reading bool
	last    CommitAuthor
	ok      bool
}

// Get is the author last read; false before the first read ends or when the last found none.
func (w *AuthorWatch) Get() (CommitAuthor, bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.reading && time.Since(w.at) >= AuthorEvery {
		w.reading = true
		go func() {
			author, ok := OwnAuthor(w.Home)
			w.mu.Lock()
			w.last, w.ok, w.at, w.reading = author, ok, time.Now(), false
			w.mu.Unlock()
		}()
	}
	return w.last, w.ok
}
