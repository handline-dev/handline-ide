package runner

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// offerOf is an offer of version v whose files hold data, and a read that serves them in pieces of 3 bytes.
func offerOf(v string, data map[string]string) (BuildOffer, func(string, int64) ([]byte, error)) {
	o := BuildOffer{Version: v}
	for _, n := range BuildNames {
		sum := sha256.Sum256([]byte(data[n]))
		o.Files = append(o.Files, BuildFile{Name: n, Size: int64(len(data[n])), Sum: hex.EncodeToString(sum[:])})
	}
	return o, func(name string, off int64) ([]byte, error) {
		return []byte(data[name][off:min(off+3, int64(len(data[name])))]), nil
	}
}

// The master's build is kept once each file's sha256 is the one named, the newest replacing the one before in place; a file whose
// sha256 is not is refused, says why, and leaves the kept build as it was.
func TestTheMastersBuildIsKeptOnlyWhenItsSumsMatch(t *testing.T) {
	home := t.TempDir()
	o, read := offerOf("v1", map[string]string{"handlined": "daemon one", "hl": "cli one"})
	if err := fetchBuild(home, o, read); err != nil {
		t.Fatal(err)
	}
	kept := KeptBuild(home, "v1")
	if b, _ := os.ReadFile(kept); string(b) != "daemon one" || KeptBuild(home, "v2") != "" {
		t.Fatalf("kept %q: %q", kept, b)
	}
	if fi, err := os.Stat(filepath.Join(BuildDir(home), "hl")); err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("hl: %v %v", fi, err)
	}
	o, read = offerOf("v2", map[string]string{"handlined": "daemon two", "hl": "cli two"})
	o.Files[1].Sum = strings.Repeat("0", 64)
	err := fetchBuild(home, o, read)
	if err == nil || !strings.Contains(err.Error(), "hl: its sha256 is") || !strings.Contains(err.Error(), "not the 0000") {
		t.Fatalf("a wrong sum: %v", err)
	}
	if KeptBuild(home, "v1") == "" || KeptBuild(home, "v2") != "" {
		t.Fatal("a refused build replaced the kept one")
	}
	if _, err := os.Stat(BuildDir(home) + ".part"); !os.IsNotExist(err) {
		t.Fatalf("the part folder stayed: %v", err)
	}
	o, read = offerOf("v2", map[string]string{"handlined": "daemon two", "hl": "cli two"})
	if err := fetchBuild(home, o, read); err != nil || KeptBuild(home, "v2") == "" || KeptBuild(home, "v1") != "" {
		t.Fatalf("the newest: %v", err)
	}
}

// A link that drops during the download costs only the piece in flight: the next fetch goes on from what arrived, and the update
// finishes. What another build left is not gone on with.
func TestADroppedLinkDoesNotStartTheBuildOver(t *testing.T) {
	home := t.TempDir()
	o, read := offerOf("v1", map[string]string{"handlined": "daemon one", "hl": "cli one"})
	asked, left := map[string]int{}, 2
	dropping := func(name string, off int64) ([]byte, error) {
		if left == 0 {
			return nil, errors.New("the link to the main computer ended")
		}
		left--
		asked[fmt.Sprint(name, " ", off)]++
		return read(name, off)
	}
	drops := 0
	for ; drops < 10; drops, left = drops+1, 2 {
		if err := fetchBuild(home, o, dropping); err == nil {
			break
		}
	}
	if b, _ := os.ReadFile(KeptBuild(home, "v1")); string(b) != "daemon one" || drops == 0 {
		t.Fatalf("after %d drops kept %q", drops, b)
	}
	for piece, n := range asked {
		if n != 1 {
			t.Fatalf("asked %d times for %s", n, piece)
		}
	}

	o, read = offerOf("v2", map[string]string{"handlined": "daemon two", "hl": "cli two"})
	left = 1
	if err := fetchBuild(home, o, dropping); err == nil {
		t.Fatal("no drop")
	}
	o, read = offerOf("v3", map[string]string{"handlined": "daemon three", "hl": "cli three"})
	if err := fetchBuild(home, o, read); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(KeptBuild(home, "v3")); string(b) != "daemon three" {
		t.Fatalf("kept %q", b)
	}
}

// A kept part that does not check is fetched again once; wrong a second time, the build is refused.
func TestAKeptPartWrongTwiceRefusesTheBuild(t *testing.T) {
	home := t.TempDir()
	o, read := offerOf("v1", map[string]string{"handlined": "daemon one", "hl": "cli one"})
	part := filepath.Join(BuildDir(home)+".part", partName(o.Files[0]))
	r := &Runner{}
	for i, want := range []bool{false, true} {
		if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(part, []byte("wrong"), 0o755); err != nil {
			t.Fatal(err)
		}
		err := fetchBuild(home, o, read)
		if err == nil {
			t.Fatal("a wrong part checked")
		}
		if got := r.wrongAgain("v1", err); got != want {
			t.Fatalf("time %d: refused %v, %v", i+1, got, err)
		}
		if _, err := os.Stat(part); !os.IsNotExist(err) {
			t.Fatalf("the wrong part stayed: %v", err)
		}
	}
}

// A session the runner holds goes on through its start again on the master's build: the new process takes it from runner.json, its
// terminal not closed, and its heartbeat names it.
func TestASessionGoesOnThroughTheStartAgain(t *testing.T) {
	home := t.TempDir()
	tm, tok := &fakeTerm{}, &fakeTokens{kept: map[string]int{}}
	r, err := Start(Config{Home: home, Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
		t.Fatal(err)
	}
	r.Close()
	again, err := Start(Config{Home: home, Term: tm, Tokens: tok, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer again.Close()
	sessions, _ := again.Beat()["sessions"].([]any)
	if len(sessions) != 1 || fmt.Sprint(sessions[0]) != "map[agent:bob handle:%1]" || len(tm.closed) != 0 {
		t.Fatalf("after the start again: %+v, closed %v", again.Beat()["sessions"], tm.closed)
	}
}

// The master's build is started again on only once no agent turn runs here, unless a person's Update asked for it now: an offer while a
// turn runs is left for a later heartbeat's answer.
func TestTheMastersBuildIsTakenOnlyWhenNoTurnRunsOrOnUpdate(t *testing.T) {
	for _, update := range []bool{false, true} {
		home := t.TempDir()
		r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
		if err != nil {
			t.Fatal(err)
		}
		defer r.Close()
		if _, err := r.serve("runner.terminal.open", map[string]any{"agent": "bob", "folder": home, "command": "claude"}); err != nil {
			t.Fatal(err)
		}
		r.turns.OnEnd(func(string) int { return 0 }, nil) // the fake pane has no process to watch
		o, read := offerOf("v9", map[string]string{"handlined": "daemon nine", "hl": "cli nine"})
		if err := fetchBuild(home, o, read); err != nil { // kept already: the take reads nothing over the link
			t.Fatal(err)
		}
		o.Now = update
		r.turns.Hook("bob", "UserPromptSubmit", map[string]any{}, 1)
		r.takeBuild(o)
		if !update {
			if r.fetching.Load() {
				t.Fatal("taken while a turn runs")
			}
			r.turns.Hook("bob", "Stop", map[string]any{}, 2)
			r.takeBuild(o)
		}
		select {
		case <-r.Again():
		case <-time.After(10 * time.Second):
			t.Fatalf("update %v: not started again", update)
		}
		if r.AgainExe() != KeptBuild(home, "v9") {
			t.Fatalf("started again on %q", r.AgainExe())
		}
	}
}

// The master's build is not taken by itself while the app here does not allow it; a person's Update takes it all the same.
func TestTheMastersBuildWaitsForTheAppHereToAllowIt(t *testing.T) {
	home := t.TempDir()
	r, err := Start(Config{Home: home, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	says := func(body string) {
		t.Helper()
		if err := os.WriteFile(AppFile(home), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	o, read := offerOf("v9", map[string]string{"handlined": "daemon nine", "hl": "cli nine"})
	if err := fetchBuild(home, o, read); err != nil {
		t.Fatal(err)
	}
	says(`{"version":"0.1.0","may_install":false}`)
	r.takeBuild(o)
	if r.fetching.Load() {
		t.Fatal("taken while the app holds updates")
	}
	says(`{"version":"0.1.0","may_install":true}`)
	r.takeBuild(o)
	select {
	case <-r.Again():
	case <-time.After(10 * time.Second):
		t.Fatal("not started again once the app allows it")
	}
}
