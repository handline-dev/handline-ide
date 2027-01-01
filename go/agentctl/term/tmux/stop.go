package tmux

import (
	"sync"
	"time"
)

// stopGrace is how long a listing may still take once StopListing is called: a tmux that works answers well within it.
const stopGrace = time.Second

var (
	// listingStop is closed by StopListing; a test puts a new one in its place.
	listingStop     = make(chan struct{})
	stopListingOnce sync.Once
)

// StopListing bounds the wait for every pane listing, those under way and later ones, to stopGrace: one that has not answered by then
// is killed and answers as a tmux that cannot say. It is for a process that is stopping, and does not end: a stop must not wait for a
// stuck listing, while the work in hand still sees the panes of a tmux that answers.
func StopListing() { stopListingOnce.Do(func() { close(listingStop) }) }
