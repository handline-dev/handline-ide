package tmux_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/agentctl/term/tmux"
)

// listingTmux is a tmux on PATH whose list-panes prints the file panes and whose every call is logged; sock is the socket file the
// listing names.
func listingTmux(t *testing.T) (host tmux.Tmux, setPanes func(rows ...[4]string), count func(cmd string) int, sock string) {
	t.Helper()
	dir := t.TempDir()
	log, panes := filepath.Join(dir, "calls"), filepath.Join(dir, "panes")
	sock = filepath.Join(dir, "sock")
	script := "#!/bin/sh\nprintf '%s\\n' \"$4\" >> " + log + "\ncase \"$4\" in\n  list-panes) cat " + panes + ";;\nesac\nexit 0\n"
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	if err := os.WriteFile(sock, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	setPanes = func(rows ...[4]string) { // id, pid, agent, shell
		var s strings.Builder
		for _, r := range rows {
			s.WriteString(strings.Join(append(r[:], sock), "\t") + "\n")
		}
		if err := os.WriteFile(panes, []byte(s.String()), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	count = func(cmd string) int {
		b, _ := os.ReadFile(log)
		n := 0
		for _, l := range strings.Split(string(b), "\n") {
			if l == cmd {
				n++
			}
		}
		return n
	}
	return tmux.Tmux{Place: term.Place{Socket: t.Name()}}, setPanes, count, sock
}

func TestEveryPanesAgentShellAndPidComeFromOneListing(t *testing.T) {
	host, setPanes, count, sock := listingTmux(t)
	setPanes([4]string{"%1", "101", "alice", ""}, [4]string{"%2", "102", "", "bob"})
	if a, ok := host.PaneAgent("%1"); a != "alice" || !ok {
		t.Fatalf("%q %v", a, ok)
	}
	if s, ok := host.PaneShell("%2"); s != "bob" || !ok || host.PanePid("%2") != 102 || host.PanePid("%1") != 101 {
		t.Fatalf("%q %v", s, ok)
	}
	if n := count("list-panes"); n != 1 {
		t.Fatalf("%d listings for four questions", n)
	}
	// A pane opened since is listed again; one not listed is not known.
	setPanes([4]string{"%1", "101", "alice", ""}, [4]string{"%3", "103", "carol", ""})
	if a, _ := host.PaneAgent("%3"); a != "carol" {
		t.Fatalf("%q", a)
	}
	if _, ok := host.PaneAgent("%2"); ok || count("list-panes") != 3 {
		t.Fatalf("a pane gone from the listing is known: %v", ok)
	}
	// A change made here drops what was kept.
	host.CloseTerminal("%3", true)
	setPanes([4]string{"%1", "101", "dave", ""})
	if a, _ := host.PaneAgent("%1"); a != "dave" {
		t.Fatalf("kept across a change: %q", a)
	}
	// A new server (a new socket file) reuses pane ids: nothing kept from the old one answers.
	if err := os.Remove(sock); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(sock, []byte("x"), 0o700); err != nil {
		t.Fatal(err)
	}
	setPanes([4]string{"%1", "201", "erin", ""})
	if a, _ := host.PaneAgent("%1"); a != "erin" {
		t.Fatalf("an old server's answer: %q", a)
	}
}

func TestAHoldSharesOneListOfTerminalsUntilAPaneChanges(t *testing.T) {
	host, setPanes, count, _ := listingTmux(t)
	setPanes([4]string{"%1", "101", "alice", ""})
	host.ListTerminals()
	host.ListTerminals()
	if n := count("list-panes"); n != 2 {
		t.Fatalf("without a hold each list is read: %d", n)
	}
	release := host.Hold()
	host.ListTerminals()
	setPanes([4]string{"%1", "101", "alice", ""}, [4]string{"%2", "102", "bob", ""})
	if got := host.ListTerminals(); len(got) != 1 || count("list-panes") != 3 {
		t.Fatalf("a hold read again: %v", got)
	}
	host.RespawnTerminal("%1")
	if got := host.ListTerminals(); len(got) != 2 || count("list-panes") != 4 {
		t.Fatalf("a hold kept the list across a change: %v", got)
	}
	release()
	release()
	host.ListTerminals()
	if n := count("list-panes"); n != 5 {
		t.Fatalf("read after the hold: %d", n)
	}
}

// A restarted shell gets the place's variables again, as a new window does: tmux keeps a window's -e variables for its first process only.
func TestARestartedShellKeepsThePlacesVariables(t *testing.T) {
	dir := t.TempDir()
	log := filepath.Join(dir, "calls")
	if err := os.WriteFile(filepath.Join(dir, "tmux"), []byte("#!/bin/sh\nprintf '%s\\n' \"$*\" >> "+log+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	host := tmux.Tmux{Place: term.Place{Socket: t.Name(), Env: []string{"HANDLINE_HOME=/scratch"}}}
	if ok, why := host.RespawnTerminal("%1"); !ok {
		t.Fatal(why)
	}
	calls, err := os.ReadFile(log)
	if err != nil || !strings.Contains(string(calls), "respawn-pane -k -e HANDLINE_HOME=/scratch -t %1") {
		t.Fatalf("%q %v", calls, err)
	}
}
