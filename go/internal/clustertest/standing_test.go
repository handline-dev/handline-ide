package clustertest

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// oneMain waits until exactly one of a and b is the main computer and the other is linked to it as its runner, and answers the two.
func oneMain(t *testing.T, a, b *cluster.Node) (main, other *cluster.Node) {
	t.Helper()
	leads := func(n *cluster.Node) bool {
		got, err := n.Call("node.status", nil)
		if err != nil {
			return false
		}
		m, _ := got["master"].(map[string]any)
		return m["id"] == joined.NodeIDOf(n.Home)
	}
	waitFor(t, "one main computer with the other as its runner", func() bool {
		aLeads, bLeads := leads(a), leads(b)
		if aLeads == bLeads {
			return false
		}
		main, other = a, b
		if bLeads {
			main, other = b, a
		}
		m, ok := other.Joined()
		rw := row(main, joined.NodeIDOf(other.Home))
		return ok && m.Node == joined.NodeIDOf(main.Home) && rw != nil && rw["online"] == true
	})
	return main, other
}

// setRun writes a run named name on n.
func setRun(n *cluster.Node, name string) error {
	_, err := n.Call("run.set", map[string]any{"name": name, "scope": "mac", "cmds": []any{"make " + name}, "request_id": "standing-" + name})
	return err
}

// A kill of either side in each step of a move leaves exactly one computer that takes writes, with every write answered before.
func TestAKillInAnyStepOfAMoveLeavesOneMainComputer(t *testing.T) {
	t.Parallel()
	for _, at := range []struct {
		event    joined.Event
		byRunner bool // the step is the runner's, else the main computer's
	}{
		{joined.HandoverAsked, false}, {joined.Stopped, false}, {joined.Copied, false}, {joined.TakeOver, true}, {joined.Restored, true},
	} {
		for _, killRunner := range []bool{false, true} {
			name := fmt.Sprintf("%s kill %s", at.event, map[bool]string{false: "main", true: "runner"}[killRunner])
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				c := Start(t, Opts{})
				r := c.Runners[0]
				ready(t, c, r, r)
				if err := setRun(c.Master, "kept"); err != nil {
					t.Fatal(err)
				}
				time.Sleep(3 * time.Second) // past the copier's sync, so the minute compacted next holds the write
				copied(t, c.Master, r)
				holder, victim := c.Master, c.Master
				if at.byRunner {
					holder = r
				}
				if killRunner {
					victim = r
				}
				hold := joined.HoldFile(holder.Home)
				if err := os.WriteFile(hold, []byte(at.event), 0o600); err != nil {
					t.Fatal(err)
				}
				promoted := make(chan result, 1)
				go func() { out, err := r.Hl("node", "promote"); promoted <- result{out, err} }()
				waitFor(t, holder.Name+" at "+string(at.event), func() bool { _, err := os.Stat(hold + ".held"); return err == nil })
				if err := victim.Kill(); err != nil {
					t.Fatal(err)
				}
				if err := os.Remove(hold); err != nil {
					t.Fatal(err)
				}
				if err := victim.Restart(); err != nil {
					t.Fatal(err)
				}
				<-promoted
				main, other := oneMain(t, c.Master, r)
				// A main computer still checking takes none for up to a minute.
				waitFor(t, main.Name+" taking writes", func() bool { return setRun(main, "after") == nil })
				if err := setRun(other, "refused"); err == nil {
					t.Fatalf("%s takes writes beside %s", other.Name, main.Name)
				}
				got, err := main.Call("run.list", nil)
				if err != nil || !strings.Contains(fmt.Sprint(got), "make kept") {
					t.Fatalf("the write answered before the move is not on %s: %v %v", main.Name, got, err)
				}
			})
		}
	}
}

// Make main pressed on the main computer, on a device whose take over fails after it accepted: the action says why at once.
func TestAFailedMakeMainSaysWhy(t *testing.T) {
	t.Parallel()
	c := Start(t, Opts{})
	r := c.Runners[0]
	ready(t, c, r, r)
	copied(t, c.Master, r)
	// A folder with something in it where the copy is restored to: the restore cannot write there.
	if err := os.MkdirAll(filepath.Join(paths.DBFile(r.Home)+".restoring", "in-the-way"), 0o700); err != nil {
		t.Fatal(err)
	}
	node := joined.NodeIDOf(r.Home)
	device, _ := row(c.Master, node)["device"].(string)
	if _, err := c.Master.Call("device.make_master", map[string]any{"device": device, "request_id": "make-master"}); err != nil {
		t.Fatal(err)
	}
	failedWith(t, c.Master, node, "the copy did not restore")
}

// failedWith waits until main says node's make main action failed for why.
func failedWith(t *testing.T, main *cluster.Node, node, why string) {
	t.Helper()
	waitFor(t, "the failed make main action saying "+why, func() bool {
		last, _ := row(main, node)["last_action"].(map[string]any)
		return last["kind"] == "make_main" && last["state"] == "failed" && strings.Contains(fmt.Sprint(last["said"]), why)
	})
}
