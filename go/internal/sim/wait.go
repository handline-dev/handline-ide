package sim

import (
	"errors"
	"os"
	"time"
)

// BootWait is Boot that, while another holder has the device, waits up to span for it to be let go and then claims it as Boot does: of
// two waiters the one whose claim lands first wins and the other waits on. It wakes when a hold is made or let go under the home, or when
// the holder's process (a boot still running, a background job) ends, never on a timer; past span it fails as Boot does, naming the
// holder.
func (e *Env) BootWait(agent, want string, span time.Duration) (*Booted, error) {
	deadline := time.Now().Add(span)
	for {
		if err := os.MkdirAll(e.dir("devices"), 0o755); err != nil {
			return nil, err
		}
		w, err := watchHolds(e.dir("devices")) // before the try: a hold let go after it still wakes the wait
		if err != nil {
			return nil, err
		}
		b, err := e.Boot(agent, want)
		var busy *InUse
		left := time.Until(deadline)
		if !errors.As(err, &busy) || left <= 0 {
			w.close()
			return b, err
		}
		if h := busy.held; h != nil {
			for _, pid := range []int{h.Booting, h.Job} {
				if pid > 0 {
					w.exit(pid)
				}
			}
		}
		w.wait(left)
		w.close()
	}
}
