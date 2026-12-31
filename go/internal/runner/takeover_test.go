package runner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

// takeoverRunner is a runner of node "b" that keeps a copy, whose master was last seen unseen ago, and sees view on the relay.
func takeoverRunner(t *testing.T, holders []CopyHolder, unseen time.Duration, view hlclient.RelayView, probeErr error) *Runner {
	t.Helper()
	home := t.TempDir()
	if _, err := joined.NodeID(home, func() (string, error) { return "b", nil }); err != nil {
		t.Fatal(err)
	}
	dir := boardcopy.Dir(home)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "snapshot"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(holders)
	if err := os.WriteFile(HoldersFile(home), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return &Runner{
		cfg: Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Door: func() *Door { return &Door{Addr: "127.0.0.1:1"} },
			Log: func(string, ...any) {}, RelayProbe: func(time.Duration) (hlclient.RelayView, error) { return view, probeErr }},
		seenAt: time.Now().Add(-unseen),
	}
}

// The relay lists a machine the others on it, never itself, so no view here names this machine's "rb".
var twoHolders = []CopyHolder{{Node: "a", Relay: "ra", Upto: 10}, {Node: "b", Relay: "rb", Upto: 20}}

func TestAMachineTakesOverWhenTheMasterIsGoneOnTheRelayToo(t *testing.T) {
	r := takeoverRunner(t, twoHolders, 3*time.Minute, hlclient.RelayView{Owners: map[string]bool{"ra": true}}, nil)
	if due, why := r.takeoverDue(); !due {
		t.Fatalf("not due: %s", why)
	}
}

func TestAMachineDoesNotTakeOverWhileTheMasterAnswersOnTheRelay(t *testing.T) {
	r := takeoverRunner(t, twoHolders, 3*time.Minute, hlclient.RelayView{Answered: true}, nil)
	if due, _ := r.takeoverDue(); due {
		t.Fatal("took over from a master the relay still sees")
	}
}

func TestAMachineDoesNotTakeOverBeforeTwoMinutes(t *testing.T) {
	r := takeoverRunner(t, twoHolders, MasterGoneAfter-10*time.Second, hlclient.RelayView{}, nil)
	if due, _ := r.takeoverDue(); due {
		t.Fatal("took over before the master was gone for two minutes")
	}
}

func TestAMachineThatCannotReachTheRelayDoesNotTakeOver(t *testing.T) {
	r := takeoverRunner(t, twoHolders, 3*time.Minute, hlclient.RelayView{}, os.ErrDeadlineExceeded)
	if due, _ := r.takeoverDue(); due {
		t.Fatal("took over with no word from the relay")
	}
	r = takeoverRunner(t, []CopyHolder{{Node: "b", Upto: 20}}, 3*time.Minute, hlclient.RelayView{}, nil)
	if due, _ := r.takeoverDue(); due {
		t.Fatal("took over while this machine has no place on the relay")
	}
}

func TestOnlyTheFreshestCopyHolderOnTheRelayTakesOver(t *testing.T) {
	owners := map[string]bool{"ra": true}
	older := takeoverRunner(t, []CopyHolder{{Node: "a", Relay: "ra", Upto: 30}, {Node: "b", Relay: "rb", Upto: 20}}, 3*time.Minute, hlclient.RelayView{Owners: owners}, nil)
	if due, why := older.takeoverDue(); due || !strings.Contains(why, "a") {
		t.Fatalf("the older copy took over: %v %s", due, why)
	}
	// A fresher holder the relay does not show may be between dials: it is waited for, then passed over.
	ranked := []CopyHolder{{Node: "a", Relay: "ra", Upto: 30}, {Node: "b", Relay: "rb", Upto: 20}}
	early := takeoverRunner(t, ranked, 3*time.Minute, hlclient.RelayView{}, nil)
	if due, _ := early.takeoverDue(); due {
		t.Fatal("took over before the fresher holder had its turn")
	}
	late := takeoverRunner(t, ranked, 6*time.Minute, hlclient.RelayView{}, nil)
	if due, why := late.takeoverDue(); !due {
		t.Fatalf("the freshest holder is off the relay, and this one did not take over: %s", why)
	}
}

func TestAMachineNotKeepingACopyDoesNotTakeOver(t *testing.T) {
	r := takeoverRunner(t, []CopyHolder{{Node: "a", Relay: "ra", Upto: 10}}, 3*time.Minute, hlclient.RelayView{Owners: map[string]bool{"ra": true}}, nil)
	if due, _ := r.takeoverDue(); due {
		t.Fatal("a machine the master does not list as keeping a copy took over")
	}
}

func TestSuccessorBreaksATieByNodeId(t *testing.T) {
	all := func(CopyHolder) bool { return true }
	got := Successor([]CopyHolder{{Node: "b", Upto: 5}, {Node: "c", Upto: 5}, {Node: "d", Upto: 4}}, all)
	if got != "c" {
		t.Fatalf("successor %q", got)
	}
	if !(hlclient.MasterSays{Number: 5, Node: got}).Above(5, "c") && got != "c" {
		t.Fatal("the tie-break is not the order two masters of one number are ranked in")
	}
	if got := Successor([]CopyHolder{{Node: "a"}}, all); got != "" {
		t.Fatalf("a holder with no copy named %q", got)
	}
}

// A master that answers on the relay between the first read and the second stops the take over.
func TestATakeOverIsReadAgainJustBeforeIt(t *testing.T) {
	r := takeoverRunner(t, twoHolders, 3*time.Minute, hlclient.RelayView{}, nil)
	calls := 0
	r.cfg.RelayProbe = func(time.Duration) (hlclient.RelayView, error) {
		calls++
		return hlclient.RelayView{Owners: map[string]bool{"ra": true}, Answered: calls > 1}, nil
	}
	r.stop = make(chan struct{})
	r.takeOverUnseen()
	if calls != 2 || r.promoting.Load() {
		t.Fatalf("calls %d, promoting %v", calls, r.promoting.Load())
	}
}
