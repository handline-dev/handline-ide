package ghlogin

import (
	"sync"
	"testing"
	"time"
)

// fakeRemote is a machine whose logins move as the test says.
type fakeRemote struct {
	mu        sync.Mutex
	state     map[string]Login
	cancelled []string
}

func (f *fakeRemote) Start(node, person string) (Login, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := node + "-" + person
	f.state[id] = Login{ID: id, State: Waiting}
	return Login{ID: id, URL: "https://github.com/login/device", Code: "WXYZ-9876"}, nil
}

func (f *fakeRemote) State(_, id string) (Login, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	l, ok := f.state[id]
	if !ok {
		return Login{}, ErrUnknown
	}
	return l, nil
}

func (f *fakeRemote) Cancel(_, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled = append(f.cancelled, id)
	return nil
}

func (f *fakeRemote) Drop(string, string) error { return nil }

func (f *fakeRemote) set(id string, l Login) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.state[id] = l
}

// A login on another machine answers that machine's page and code, ends here as it ended there with the account it connected, and a
// cancel here cancels it there; one the machine no longer knows fails.
func TestALoginOnAnotherMachineEndsAsItEndedThere(t *testing.T) {
	f := &fakeRemote{state: map[string]Login{}}
	m := &Manager{Home: t.TempDir(), Self: "n-here", Remote: f, Every: 5 * time.Millisecond}
	t.Cleanup(m.Close)
	l, err := m.StartOn("p2", "n-box")
	if err != nil || l.Code != "WXYZ-9876" || l.Machine != "n-box" || l.State != Waiting {
		t.Fatalf("start: %+v %v", l, err)
	}
	if _, err := m.StartOn("p2", "n-box"); err == nil {
		t.Fatal("a second login of the same person while one waits was started")
	}
	f.set("n-box-p2", Login{State: Done, Account: "kim-gh"})
	if done := waitState(t, m, l.ID, Done); done.Account != "kim-gh" || done.Code != "" {
		t.Fatalf("done: %+v", done)
	}

	l, err = m.StartOn("p2", "n-box")
	if err != nil {
		t.Fatal(err)
	}
	if err := m.Cancel(l.ID); err != nil {
		t.Fatal(err)
	}
	waitState(t, m, l.ID, Cancelled)
	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
		f.mu.Lock()
		n := len(f.cancelled)
		f.mu.Unlock()
		if n == 1 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the login was not cancelled on its machine")
		}
	}

	l, err = m.StartOn("p3", "n-box")
	if err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	delete(f.state, "n-box-p3")
	f.mu.Unlock()
	if failed := waitState(t, m, l.ID, Failed); failed.Reason == "" {
		t.Fatalf("failed: %+v", failed)
	}
}
