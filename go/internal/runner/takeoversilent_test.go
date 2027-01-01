package runner

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// silentMaster is a link's transport to a master that answers nothing: asked is closed once a pull waits on it, and a handover
// cannot be sent, which takeOver reads as no answer without waiting out its limit.
type silentMaster struct {
	asked, closed       chan struct{}
	askOnce, closedOnce sync.Once
}

func (m *silentMaster) ReadMessage(time.Duration) ([]byte, error) {
	<-m.closed
	return nil, errors.New("closed")
}

func (m *silentMaster) WriteMessage(b []byte) error {
	if strings.Contains(string(b), "node.handover") {
		return errors.New("not sent")
	}
	m.askOnce.Do(func() { close(m.asked) })
	return nil
}

func (m *silentMaster) Pending() bool { return false }

func (m *silentMaster) Close() error {
	m.closedOnce.Do(func() { close(m.closed) })
	return nil
}

func TestATakeoverFromASilentMasterDoesNotWaitForThePullAskingIt(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "") // the daemon writes the protected store; an agent running this test may not
	home := t.TempDir()
	if err := joined.Keep(home, joined.Master{Token: "hld_x"}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = joined.Forget(home) })
	m := &silentMaster{asked: make(chan struct{}), closed: make(chan struct{})}
	l := rpc.NewLink(m, nil)
	go func() { _ = l.Run(0) }()
	defer l.Close()
	r := &Runner{cfg: Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Log: t.Logf}, link: l}
	pulled := make(chan error, 1)
	go func() { pulled <- r.Pull() }()
	<-m.asked

	took := make(chan error, 1)
	go func() {
		_, err := r.takeOver()
		took <- err
	}()
	select {
	case err := <-took: // with no copy here the takeover itself fails, once it has the pull's lock
		if err == nil || !strings.Contains(err.Error(), "the copy did not restore") {
			t.Fatalf("takeover: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the takeover waits for the pull that waits on the silent master")
	}
	if err := <-pulled; !errors.Is(err, rpc.ErrHungUp) {
		t.Fatalf("pull: %v", err)
	}
}
