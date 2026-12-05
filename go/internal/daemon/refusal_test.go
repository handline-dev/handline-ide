package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/storetest"
)

// A turn refused for want of usage credits is kept under the account it ran on and the model the agent runs; any other end is not.
func TestARefusedTurnIsKeptForItsAccountAndModel(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	d, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { d.Close() })
	model := "m1"
	if _, err := team.NewRoster(home).Register("t/a", team.RegisterOpts{Model: &model}); err != nil {
		t.Fatal(err)
	}
	add := func(payload string) {
		t.Helper()
		if _, err := d.Exec("INSERT INTO events(ts, agent, account, kind, payload) VALUES(100, 'a', 'acct', 'StopFailure', ?)", payload); err != nil {
			t.Fatal(err)
		}
	}
	log := func(f string, a ...any) { t.Errorf(f, a...) }
	add(`{"error": "rate_limit", "limit": "rate_limit"}`)
	if noteRefusal(d, home, "a", log); len(refusedBy(t, d, model)) != 0 {
		t.Fatal("a usage wall was kept as a refusal")
	}
	add(`{"error": "rate_limit", "error_code": "credits_required"}`)
	if noteRefusal(d, home, "a", log); !refusedBy(t, d, model)["acct"] {
		t.Fatal("not kept")
	}
}

func refusedBy(t *testing.T, d db.Q, model string) map[string]bool {
	t.Helper()
	got, err := db.RefusedBy(d, model)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
