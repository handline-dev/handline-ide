package prompts

import "sync"

// hookWaits are the calls waiting now, by their prompt row, each with the rule its Always allow keeps ("" for none), what else an Always
// allow keeps (a capture's app, nil for none) and a question's option labels: held here, from the call's own input, since the row's
// detail is in a database every agent can write.
type hookWaits struct {
	mu     sync.Mutex
	by     map[int64]chan Decision
	rules  map[int64]string
	keeps  map[int64]func() error
	labels map[int64][]string
}

// open runs insert, which opens a row or takes one back and gives its id (0 when none), and holds the row's wait in the same lock: an
// answer that finds the row finds its wait too. insert is told which rows a call waits on now.
func (w *hookWaits) open(insert func(waited func(int64) bool) (int64, error), rule string, keep func() error, labels []string) (int64, chan Decision, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	id, err := insert(func(id int64) bool { return w.by[id] != nil })
	if err != nil || id == 0 {
		return 0, nil, err
	}
	if w.by == nil {
		w.by, w.rules, w.keeps, w.labels = map[int64]chan Decision{}, map[int64]string{}, map[int64]func() error{}, map[int64][]string{}
	}
	ch := make(chan Decision, 1)
	w.by[id], w.rules[id], w.keeps[id], w.labels[id] = ch, rule, keep, labels
	return id, ch, nil
}

// optionLabels are the labels of the question the waiting call on id asked.
func (w *hookWaits) optionLabels(id int64) []string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.labels[id]
}

// rule is the rule the waiting call on id offers, "" for none or no call.
func (w *hookWaits) rule(id int64) string {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.rules[id]
}

// keep is what an Always allow of the waiting call on id keeps besides a rule or a grant, nil for nothing or no call.
func (w *hookWaits) keep(id int64) func() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.keeps[id]
}

func (w *hookWaits) waiting(id int64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.by[id] != nil
}

// unlessWaited runs fn on row id under the lock, unless a call waits on it: a call that takes the row back takes the lock too.
func (w *hookWaits) unlessWaited(id int64, fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by[id] == nil {
		fn()
	}
}

// endWait ends the call's wait on id and runs fn in the same lock, unless an answer took the wait first.
func (w *hookWaits) endWait(id int64, fn func()) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.by[id] == nil {
		return
	}
	w.drop(id)
	fn()
}

func (w *hookWaits) drop(id int64) {
	delete(w.by, id)
	delete(w.rules, id)
	delete(w.keeps, id)
	delete(w.labels, id)
}

func (w *hookWaits) take(id int64) chan Decision {
	w.mu.Lock()
	defer w.mu.Unlock()
	ch := w.by[id]
	w.drop(id)
	return ch
}
