package clustertest

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
)

// The master killed and taken over while signed in: the new master still gives its devices the old master's key, which the board's copy
// says is the owner's machine, so they find the old one over the relay if it is made the main computer again. An owner registration
// made at the account server with no word from a master is given by neither, and the old master back as a runner keeps the
// registration it had.
func TestAMasterThatTookOverStillGivesTheOldMastersKey(t *testing.T) {
	t.Parallel()
	server := accounttest.Start()
	t.Cleanup(server.Close)
	c := Start(t, Opts{Runners: 2, Env: []string{"HANDLINE_ACCOUNT_SERVER=" + server.URL}})
	r1, r2 := c.Runners[0], c.Runners[1]
	if _, err := c.Master.Call("signin.start", map[string]any{"code": "browser-code", "code_verifier": "verifier", "request_id": "signin"}); err != nil {
		t.Fatal(err)
	}
	var old string
	waitFor(t, "the master's registration", func() bool {
		for _, d := range server.Devices() {
			if d.Email != "" {
				old = d.EncPub
			}
		}
		return old != ""
	})
	kp, err := relay.NewKeypair()
	if err != nil {
		t.Fatal(err)
	}
	stranger := relay.EncodeKey(kp.Public)
	if g, err := accountsrv.New(server.URL).FinishSignIn("browser-code", "verifier", "desktop", stranger, ""); err != nil || !g.Device.Owner {
		t.Fatalf("the stranger's sign-in: %+v %v", g, err)
	}
	keys := func(n *cluster.Node) []string {
		m, _ := n.Joined()
		return m.Keys
	}
	ready(t, c, r1, r2)
	waitFor(t, "the runners' places on the relay", func() bool { // both registrations and the next heartbeats have arrived
		return len(keys(r1)) == 3 && len(keys(r2)) == 3
	})
	first, err := relay.DecodePeerKey(keys(r2)[0]) // the master's own: its X25519 key and the fingerprint of its ML-KEM key
	oldKey, _ := relay.DecodeKey(old)
	if err != nil || len(first) != 64 || !bytes.Equal(first[:32], oldKey) {
		t.Fatalf("the master's own key as r2 holds it: %v, want the registered %s and a fingerprint", keys(r2), old)
	}
	if slices.Contains(keys(r1), stranger) || slices.Contains(keys(r2), stranger) {
		t.Fatalf("the master's keys: %v and %v, its own %s, a stranger's %s", keys(r1), keys(r2), old, stranger)
	}
	oldOwn := keys(r2)[0]
	share(t, c.Master, c.Master) // the old main computer stays one that can be it again, and so keeps its key listed
	copied(t, c.Master, r1)
	// The approval reaches runner1 by a heartbeat, not with the board's copy; without it, runner1 lists the old one's key for no one.
	waitFor(t, "runner1 told the old main computer is shared", func() bool {
		kept := &protected.Store{Root: protected.RootUnder(r1.UserHome(), r1.Home)}
		return owners.Shares(kept)[joined.NodeIDOf(c.Master.Home)].State == owners.ShareApproved
	})
	if err := c.Master.Kill(); err != nil {
		t.Fatal(err)
	}
	if out, err := r1.Hl("node", "promote"); err != nil || !strings.Contains(out, "(number 2), from its copy") {
		t.Fatalf("promote: %v: %s", err, out)
	}
	waitFor(t, "runner1 as main computer number 2", func() bool { return isMaster(r1, joined.NodeIDOf(r1.Home), 2) })
	// A list's first key is its main computer's own, with the fingerprint, so it never equals old: a list the old one made is told apart by oldOwn.
	waitFor(t, "runner2's keys from the new main computer", func() bool {
		got := keys(r2)
		return len(got) > 0 && got[0] != oldOwn && slices.Contains(got, old) // the old one's own list holds old only with a fingerprint
	})
	newOwn := keys(r2)[0]
	if got := keys(r2); len(got) != 3 || !slices.Contains(got, old) || slices.Contains(got, stranger) {
		t.Fatalf("the new main computer's keys: %v, the old one's %s, a stranger's %s", got, old, stranger)
	}

	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	joinedAsRunner(t, r1, c.Master, 1)
	waitFor(t, "the old main computer's keys from the new one", func() bool { got := keys(c.Master); return len(got) == 3 && got[0] == newOwn })
	registered := 0
	for _, d := range server.Devices() {
		if d.EncPub == old {
			registered++
		}
	}
	if got := keys(c.Master); registered != 1 || !slices.Contains(got, old) || slices.Contains(got, stranger) {
		t.Fatalf("the old main computer back: %d registrations of it, keys %v", registered, got)
	}
}
