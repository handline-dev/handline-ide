package procload

import (
	"cmp"
	"context"
	"runtime"
	"time"

	"github.com/handline/handline/go/scheduler/sysres"
)

const readTimeout = 10 * time.Second

type sampleInputs struct {
	rows      []Raw
	listeners []Listener
	panes     map[string]int
	machine   sysres.Machine
	read      bool
	woken     chan struct{}
}

func (t *Tracker) readInputs(ctx context.Context, now int64) (out sampleInputs, err error) {
	limit := cmp.Or(t.ReadTimeout, readTimeout)
	// Asked before the table, so a read a Relisten waits for has a table read after its request too.
	out.read, out.woken = t.listenDue(now)
	defer func() {
		if err != nil && out.woken != nil {
			close(out.woken)
		}
	}()
	out.rows, err = readSample(ctx, limit, func(ctx context.Context) ([]Raw, error) {
		if t.Table != nil {
			return t.Table()
		}
		return psTable(ctx)
	})
	if err != nil {
		return out, err
	}
	if out.read {
		out.listeners, err = readSample(ctx, limit, t.readListeners)
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		if err != nil && t.Log != nil {
			t.Log("procload: listeners: " + err.Error())
		}
	}
	if t.Panes != nil {
		out.panes = t.Panes()
	}
	out.machine, err = readSample(ctx, limit, func(ctx context.Context) (sysres.Machine, error) {
		if t.Machine != nil {
			return t.Machine()
		}
		return sysres.ReadContext(ctx)
	})
	if ctx.Err() != nil {
		return out, ctx.Err()
	}
	if err != nil && t.Log != nil {
		t.Log("procload: " + err.Error())
	}
	out.machine.Cores = runtime.NumCPU()
	disk := t.Disk
	if disk == nil {
		disk = sysres.StatfsFree
	}
	out.machine.DiskFree, out.machine.DiskTotal, _ = disk(t.Home)
	return out, ctx.Err()
}

// readSample drops a result that did not come back before shutdown or the read limit. The reader owns no tracker state or database.
func readSample[T any](parent context.Context, limit time.Duration, read func(context.Context) (T, error)) (T, error) {
	ctx, cancel := context.WithTimeout(parent, limit)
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
		return got.value, got.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}
