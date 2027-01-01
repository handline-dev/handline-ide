package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/storetest"
)

func TestGitHubLocalReportTakesSnapshotAfterEarlierReport(t *testing.T) {
	home := t.TempDir()
	db, err := storetest.OpenAt(t, filepath.Join(home, "board.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	registry := nodes.New(db, home)
	registry.Self = "here"
	d := &Daemon{db: db, cfg: Config{Home: home, Log: func(string, ...any) {}}, nodes: registry, ghLogins: &ghlogin.Manager{Home: home}}
	d.githubReportMu.Lock()
	done := make(chan struct{})
	go func() { d.reportOwnGitHub(); close(done) }()
	dir, err := github.Pending(home, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "hosts.yml"), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := github.Keep(home, "p1", dir, github.Who{ID: 42, Login: "person"}); err != nil {
		t.Fatal(err)
	}
	d.githubReportMu.Unlock()
	<-done
	row, err := githubconn.Get(db, "p1", "here")
	if err != nil || row.State != githubconn.Connected || row.Login != "person" {
		t.Fatalf("report did not see the connection: %+v, %v", row, err)
	}
}

func TestGitHubRestartSettlesActionAlreadyReportedConnected(t *testing.T) {
	for _, state := range []string{"connected", "refused", "absent"} {
		t.Run(state, func(t *testing.T) {
			home := t.TempDir()
			db, err := storetest.OpenAt(t, filepath.Join(home, "board.db"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = db.Close() })
			row, err := githubconn.Begin(db, "p1", "here", 10)
			if err != nil {
				t.Fatal(err)
			}
			action, _, err := actions.Begin(db, actions.KindGitHub, "p1", "", ghlogin.Waiting, map[string]any{"machine": "here", "login_id": row.Attempt}, 10)
			if err != nil {
				t.Fatal(err)
			}
			who := github.Who{ID: 1, Login: "person", Conn: row.Attempt}
			if _, err := githubconn.Apply(db, "p1", "here", githubconn.Event{Kind: githubconn.Report, Present: true, Who: who}); err != nil {
				t.Fatal(err)
			}
			if state == "refused" {
				if _, err := githubconn.Apply(db, "p1", "here", githubconn.Event{Kind: githubconn.Report, Present: true, Who: who, Check: "refused"}); err != nil {
					t.Fatal(err)
				}
			}
			if state == "absent" {
				if _, err := githubconn.Apply(db, "p1", "here", githubconn.Event{Kind: githubconn.Report}); err != nil {
					t.Fatal(err)
				}
			}
			d := &Daemon{db: db, cfg: Config{Home: home, Log: func(string, ...any) {}}, ghLogins: &ghlogin.Manager{Home: home, Self: "here"}}
			d.resumeGitHubAttempts()
			ended, err := actions.Get(db, action.ID)
			if err != nil || ended.State != actions.Done {
				t.Fatalf("action after restart: %+v, %v", ended, err)
			}
		})
	}
}
