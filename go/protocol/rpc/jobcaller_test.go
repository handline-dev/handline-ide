package rpc

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/peer"
	"github.com/handline/handline/go/protocol/authority"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

// A job agent-a's session started detached (420, its parent gone) and what it starts (430) call as agent-a, with agent-a's role; an
// orphan nobody adopted (500) is anonymous.
func TestADetachedJobCallsAsItsAgent(t *testing.T) {
	root := t.TempDir()
	for ns, body := range map[string]string{sessiontoken.NS: "300 5.0", sessiontoken.JobsNS: "420 8.0"} {
		if err := os.MkdirAll(filepath.Join(root, ns), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, ns, "agent-a"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	procs := map[int]peer.Proc{300: {PPid: 2, Start: "5.0"}, 420: {PPid: 1, Start: "8.0"}, 430: {PPid: 420, Start: "9.0"}, 500: {PPid: 1, Start: "9.0"}}
	a := &authority.Store{Root: root, Lookup: func(pid int) (peer.Proc, bool) { p, ok := procs[pid]; return p, ok }}
	owner := func() string { return "u1" }
	const local = true
	for _, pid := range []int{420, 430} {
		if c := identify(a, local, pid, "", owner, "founder"); c.Kind != "agent" || c.Key != "agent-a" || !c.Allows("agent") || c.Allows("member") {
			t.Errorf("pid %d: %+v", pid, c)
		}
	}
	if c := identify(a, local, 500, "", owner, "founder"); c.Kind != "anonymous" || c.Allows("agent") {
		t.Errorf("orphan: %+v", c)
	}
}
