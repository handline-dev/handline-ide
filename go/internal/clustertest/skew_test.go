package clustertest

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/cluster"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/storetest"
)

// skewCLI is a claude that opens a turn with its session, asks the master two things through its runner (a read and a message), writes
// each answer beside the transcript, and keeps its turn open until its input ends.
const skewCLI = `#!/bin/sh
[ "$1" = --version ] && { echo "2.1.0 (Claude Code)"; exit 0; }
[ -n "$HANDLINE_AGENT" ] || exit 1
r='%s'; hl='%s'
t="$r/$HANDLINE_AGENT.jsonl"
: > "$t"
mkdir -p "$CLAUDE_CONFIG_DIR/sessions"
echo '{"cwd":"'"$PWD"'","sessionId":"s-'"$HANDLINE_AGENT"'","status":"busy","updatedAt":1}' > "$CLAUDE_CONFIG_DIR/sessions/$$.json"
echo '{"session_id":"s-'"$HANDLINE_AGENT"'","transcript_path":"'"$t"'"}' | "$hl" hook UserPromptSubmit
"$hl" team > "$r/team.out" 2>&1; echo "rc=$?" >> "$r/team.out"
"$hl" say human 'from the release' > "$r/say.out" 2>&1; echo "rc=$?" >> "$r/say.out"
exec cat > /dev/null
`

// skewRelease is the build of the newest release tools/skew.sh made, and its Wire and MinWire; the test is skipped without one.
func skewRelease(t *testing.T) (bin string, wire, minWire int) {
	t.Helper()
	bin = os.Getenv("HANDLINE_SKEW_BIN")
	if bin == "" {
		t.Skip("HANDLINE_SKEW_BIN is not set: tools/check.sh --group skew builds the newest release and runs this test")
	}
	var err error
	if wire, err = strconv.Atoi(os.Getenv("HANDLINE_SKEW_WIRE")); err != nil {
		t.Fatalf("HANDLINE_SKEW_WIRE: %v", err)
	}
	if minWire, err = strconv.Atoi(os.Getenv("HANDLINE_SKEW_MIN_WIRE")); err != nil {
		t.Fatalf("HANDLINE_SKEW_MIN_WIRE: %v", err)
	}
	return bin, wire, minWire
}

// servingNoBuild holds a copy of bin's handlined with an inaccessible hl. The
// master can neither copy its build to the runner nor supply an executable
// path that would accidentally work on the same machine.
func servingNoBuild(t *testing.T, bin string) string {
	t.Helper()
	dir := t.TempDir()
	for name, mode := range map[string]os.FileMode{"handlined": 0o755, "hl": 0} {
		b, err := os.ReadFile(filepath.Join(bin, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(filepath.Join(dir, name), mode); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() { _ = os.Chmod(filepath.Join(dir, "hl"), 0o755) }) // so the folder can be removed
	return dir
}

// A master on this tree and a runner on the newest release: while the release's wire meets this one's, a session launches on the runner,
// its turn runs, and its hl calls through the runner reach the master and answer. Below this one's floor the runner takes no new
// session, says it needs an update, and takes the master's build once the master serves one.
func TestSkewARunnerOnTheLastReleaseWorksOrIsAskedToUpdate(t *testing.T) {
	t.Parallel()
	release, wire, minWire := skewRelease(t)
	root := skewRoot(t)
	stub := writeSkewCLI(t, root, filepath.Join(release, "hl"))
	c := Start(t, Opts{Bin: servingNoBuild(t, Build(t)), RunnerBin: release, Flags: []string{"-claude", stub},
		Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	q, folder, node := runnerAgent(t, c, root)
	if runner.Compatible(wire, minWire) {
		skewWorks(t, c, q, root, folder, node)
	} else {
		skewAsksForTheUpdate(t, c, q, c.Runners[0], folder, node)
	}
}

func TestSkewAMasterOnTheLastReleaseStartsAnAgentOnTheCurrentRunner(t *testing.T) {
	t.Parallel()
	release, wire, minWire := skewRelease(t)
	if !runner.Compatible(wire, minWire) {
		t.Skip("the last release and this build cannot start sessions together")
	}
	root := skewRoot(t)
	stub := writeSkewCLI(t, root, filepath.Join(Build(t), "hl"))
	c := Start(t, Opts{Bin: servingNoBuild(t, release), RunnerBin: Build(t), Flags: []string{"-claude", stub},
		Env: []string{"PATH=" + root + ":" + os.Getenv("PATH")}})
	q, folder, node := runnerAgent(t, c, root)
	skewWorks(t, c, q, root, folder, node)
}

func skewRoot(t *testing.T) string {
	t.Helper()
	root, err := os.MkdirTemp("", "hlskew")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	real, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func writeSkewCLI(t *testing.T, root, hl string) string {
	t.Helper()
	stub := filepath.Join(root, "claude")
	if err := os.WriteFile(stub, fmt.Appendf(nil, skewCLI, root, hl), 0o755); err != nil {
		t.Fatal(err)
	}
	return stub
}

func runnerAgent(t *testing.T, c *cluster.Cluster, root string) (*sql.DB, string, string) {
	t.Helper()
	r := c.Runners[0]
	node := joined.NodeIDOf(r.Home)
	login := filepath.Join(paths.AccountsDir(r.Home), "main", ".claude", ".claude.json")
	if err := os.MkdirAll(filepath.Dir(login), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(login, []byte(`{"oauthAccount":{"emailAddress":"a@example.com"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	q, err := sql.Open("sqlite", "file:"+paths.DBFile(c.Master.Home)+"?_pragma=busy_timeout(5000)") // the daemon writes it too
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { q.Close() })
	folder := filepath.Join(root, "shop")
	if err := os.Mkdir(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, folder, "init", "-q", "-b", "main")
	gitIn(t, folder, "commit", "-q", "--allow-empty", "-m", "first")
	for _, s := range []storetest.Stmt{
		storetest.Q("INSERT INTO workspaces(id, name, folder, created_at, machine) VALUES(90, 'shop', ?, 1, ?)", folder, node),
		storetest.Q("INSERT INTO agents(id, workspace, name, owner, created_at, session_mode) VALUES(91, 90, 'typist', 'p1', 1, 'terminal')")} {
		if _, err := q.Exec(string(s.Text), s.Args...); err != nil {
			t.Fatalf("%s: %v", s, err)
		}
	}
	waitFor(t, "the runner's heartbeat", func() bool {
		rw := row(c.Master, node)
		return rw != nil && rw["online"] == true && rw["version"] != nil
	})
	return q, folder, node
}

// skewWorks is a session on the release's runner launched, its turn run and its hl calls answered.
func skewWorks(t *testing.T, c *cluster.Cluster, q *sql.DB, root, folder, node string) {
	t.Helper()
	said := func() string { b, _ := os.ReadFile(filepath.Join(root, "say.out")); return string(b) }
	opened := func() bool { _, err := os.Stat(filepath.Join(root, "typist.jsonl")); return err == nil }
	for i, end := 0, time.Now().Add(MoveWait); !opened(); i++ { // again until a heartbeat has named the runner's login
		if time.Now().After(end) {
			t.Fatal("no session of the release's runner asked the master anything")
		}
		_, err := c.Master.Call("session.start", map[string]any{"agent": "typist", "repo": folder, "request_id": fmt.Sprint("skew-", i)})
		t.Logf("start: %v", err)
		time.Sleep(PollEvery)
	}
	waitFor(t, "the session's hl calls", func() bool { return strings.Contains(said(), "rc=") })
	var on string
	if err := q.QueryRow("SELECT node FROM node_sessions WHERE agent = 'a91'").Scan(&on); err != nil || on != node {
		t.Fatalf("the session is on %q, not the release's runner %q: %v", on, node, err)
	}
	waitFor(t, "the turn on the release's runner", func() bool {
		var n int
		return q.QueryRow("SELECT COUNT(*) FROM hook_applied WHERE agent = 'a91'").Scan(&n) == nil && n > 0
	})
	team, _ := os.ReadFile(filepath.Join(root, "team.out"))
	if !strings.Contains(string(team), "you are typist") || !strings.HasSuffix(strings.TrimSpace(string(team)), "rc=0") {
		t.Fatalf("hl team through the release's runner: %s", team)
	}
	if !strings.HasSuffix(strings.TrimSpace(said()), "rc=0") {
		t.Fatalf("hl say through the release's runner: %s", said())
	}
}

// skewAsksForTheUpdate is the release's runner refused a session with a reason that says to update, then on the master's build once the
// master serves it.
func skewAsksForTheUpdate(t *testing.T, c *cluster.Cluster, q *sql.DB, r *cluster.Node, folder, node string) {
	t.Helper()
	why := func() string {
		list, _ := row(c.Master, node)["blockers"].([]any)
		for _, v := range list {
			if b, _ := v.(map[string]any); b["kind"] == "version" {
				return fmt.Sprint(b["detail"])
			}
		}
		return ""
	}
	waitFor(t, "the reason the release's runner takes no work", func() bool { return strings.Contains(why(), "update it to take work") })
	if _, err := c.Master.Call("session.start", map[string]any{"agent": "typist", "repo": folder, "request_id": "skew-floor"}); err == nil {
		t.Fatal("a runner below the floor was given a session")
	}
	var placed int
	if err := q.QueryRow("SELECT COUNT(*) FROM node_sessions WHERE agent = 'a91'").Scan(&placed); err != nil || placed != 0 {
		t.Fatalf("a runner below the floor holds %d sessions: %v", placed, err)
	}
	from := logSize(r)
	c.Master.RunOn(Build(t)) // a master that serves its build offers it
	if err := c.Master.Restart(); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the release's runner on the master's build", func() bool {
		return runsOn(r, filepath.Join(runner.BuildDir(r.Home), "handlined")) && linkedAgain(r, from)
	})
}
