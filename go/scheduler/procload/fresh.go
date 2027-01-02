package procload

import (
	"context"
	"time"
)

// FreshNetwork reads sockets and then process identities, beginning after the caller's boundary.
// It does not alter the tracker's samples.
func FreshNetwork(ctx context.Context) ([]Listener, []Raw, error) {
	listeners, err := lsofListeners(ctx)
	if err != nil {
		return nil, nil, err
	}
	rows, err := psTable(ctx)
	return listeners, rows, err
}

// FreshTimeout bounds a direct process and socket check.
const FreshTimeout = 5 * time.Second
