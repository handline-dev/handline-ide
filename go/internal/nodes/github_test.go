package nodes

import (
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/protocol/rpc"
)

// Reports keep a connection for a present person and begin a fenced drop for a removed person.
func TestGitHubReportsUseDurableState(t *testing.T) {
	r := registry(t)
	for _, q := range []sqltext.SQL{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0)",
		"INSERT INTO people(id, display_name, role, created_at, removed_at, join_state) VALUES(2, 'Kim', 'member', 0, 1, 'removing')",
		"INSERT INTO people(id, display_name, role, created_at) VALUES(3, 'Lee', 'member', 0)"} {
		if _, err := r.DB.Exec(string(q)); err != nil {
			t.Fatal(err)
		}
	}
	beat := runner.Beat{Wire: runner.Wire, GitHub: []runner.BeatGitHub{
		{Person: "p2", Who: github.Who{ID: 42, Login: "kim-gh"}},
		{Person: "p3", Who: github.Who{ID: 43, Login: "lee-gh"}},
	}}
	effects, err := r.keepGitHub(r.DB, "n1", beat, 10)
	if err != nil {
		t.Fatal(err)
	}
	removed, err := githubconn.Get(r.DB, "p2", "n1")
	if err != nil || removed.State != githubconn.Disconnecting || len(effects.drops) != 1 {
		t.Fatalf("removed: %+v, drops %+v, %v", removed, effects.drops, err)
	}
	kept, err := githubconn.Get(r.DB, "p3", "n1")
	if err != nil || kept.State != githubconn.Connected || kept.Login != "lee-gh" {
		t.Fatalf("kept: %+v, %v", kept, err)
	}
}

func TestGitHubReportFromReplacedLinkCannotOverwriteNewReport(t *testing.T) {
	r := registry(t)
	oldLink, newLink := &rpc.Conn{}, &rpc.Conn{}
	r.mu.Lock()
	r.links["n1"] = oldLink
	r.mu.Unlock()
	inside, resume := make(chan struct{}), make(chan struct{})
	oldDone := make(chan error, 1)
	go func() {
		oldDone <- r.onCurrentLink(oldLink, "n1", func(q db.Q) error {
			close(inside)
			<-resume
			_, err := githubconn.ApplyTo(q, "p1", "n1", githubconn.Event{Kind: githubconn.Report, Present: true, Who: github.Who{ID: 1, Login: "old", Conn: "1-aa"}})
			return err
		})
	}()
	<-inside
	r.mu.Lock()
	r.links["n1"] = newLink
	r.mu.Unlock()
	newDone := make(chan error, 1)
	go func() {
		newDone <- r.onCurrentLink(newLink, "n1", func(q db.Q) error {
			_, err := githubconn.ApplyTo(q, "p1", "n1", githubconn.Event{Kind: githubconn.Report, Present: true, Who: github.Who{ID: 2, Login: "new", Conn: "2-bb"}})
			return err
		})
	}()
	close(resume)
	if err := <-oldDone; err != nil {
		t.Fatal(err)
	}
	if err := <-newDone; err != nil {
		t.Fatal(err)
	}
	row, err := githubconn.Get(r.DB, "p1", "n1")
	if err != nil || row.Login != "new" || row.Conn != "2-bb" {
		t.Fatalf("new report was overwritten: %+v, %v", row, err)
	}
	if err := r.onCurrentLink(oldLink, "n1", func(db.Q) error { t.Error("replaced link wrote"); return nil }); err == nil {
		t.Fatal("replaced link was accepted")
	}
}

func TestGitHubReportDropUsesTheReportingLink(t *testing.T) {
	r := registry(t)
	makeLink := func() (*rpc.Conn, <-chan string) {
		t.Helper()
		server := rpc.NewServer(noAuth{}, "abc1234", 7, "local", t.Logf)
		captured, calls := make(chan *rpc.Conn, 1), make(chan string, 1)
		server.Register("test.capture", rpc.Method{Role: "anonymous", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
			captured <- c.Root()
			return map[string]any{}, nil
		}})
		client, peer := net.Pipe()
		go func() { server.Serve(rpc.NewLineTransport(peer), 0); _ = peer.Close() }()
		link := rpc.NewLink(rpc.NewLineTransport(client), func(method string, _ map[string]any) (any, error) {
			calls <- method
			return map[string]any{}, nil
		})
		go func() { _ = link.Run(time.Minute) }()
		t.Cleanup(func() { _ = client.Close() })
		for _, method := range []string{"hello", "test.capture"} {
			if _, err := link.Call(method, map[string]any{"client": "t/1", "protocol": 1, "key": "founder"}, 5*time.Second); err != nil {
				t.Fatal(err)
			}
		}
		return <-captured, calls
	}
	oldLink, oldCalls := makeLink()
	newLink, newCalls := makeLink()
	r.mu.Lock()
	r.links["n1"] = newLink
	r.mu.Unlock()
	r.afterGitHub("n1", githubEffects{drops: []githubDrop{{person: "p1", through: 1}}}, oldLink)
	select {
	case method := <-oldCalls:
		if method != "runner.github.drop" {
			t.Fatalf("old link: %s", method)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reporting link received no drop")
	}
	select {
	case method := <-newCalls:
		t.Fatalf("replacement link received %s", method)
	default:
	}
}

// The author a runner's heartbeat carries is kept for the person whose machine it is, the last told winning, and a heartbeat with none
// leaves the kept one.
func TestARunnersHeartbeatAuthorIsKeptForItsPerson(t *testing.T) {
	r := registry(t)
	if _, err := r.DB.Exec("INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0), (2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.DB.Exec("INSERT INTO nodes(id, joined_at, person) VALUES('kims', 1, 2)"); err != nil {
		t.Fatal(err)
	}
	author := func() string {
		name, email, ok, err := db.PersonAuthor(r.DB, "p2")
		if err != nil || !ok {
			return ""
		}
		return name + " <" + email + ">"
	}
	r.Hear("kims", runner.Beat{}, time.Now())
	if got := author(); got != "" {
		t.Fatalf("no author told: %q", got)
	}
	r.Hear("kims", runner.Beat{Author: &runner.BeatAuthor{Name: "Kim", Email: "kim@example.com"}}, time.Now())
	r.Hear("kims", runner.Beat{}, time.Now())
	if got := author(); got != "Kim <kim@example.com>" {
		t.Fatalf("kept: %q", got)
	}
	r.Hear("kims", runner.Beat{Author: &runner.BeatAuthor{Name: "Kim L", Email: "kim@example.org"}}, time.Now())
	if got := author(); got != "Kim L <kim@example.org>" {
		t.Fatalf("last told: %q", got)
	}
}
