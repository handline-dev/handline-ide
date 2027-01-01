package housekeeping

import (
	"context"
	"time"
)

// orphanRead never leaves a stopped tick waiting on an operating-system process; the detached read has no board access.
func orphanRead[T any](stop <-chan struct{}, read func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		value, err := read(ctx)
		done <- result{value, err}
	}()
	select {
	case got := <-done:
		select {
		case <-stop:
			var zero T
			return zero, context.Canceled
		default:
		}
		return got.value, got.err
	case <-stop:
		var zero T
		return zero, context.Canceled
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
