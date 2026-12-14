package usagepoll

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
)

// codexAccount is a codex account in a scratch home, its CODEX_HOME holding the fixture rollout when one is named.
func codexAccount(t *testing.T, fixture string) (home string) {
	t.Helper()
	home = t.TempDir()
	dir := teamtest.AccountDir(t, home, "cx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "vendor"), []byte("codex\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if fixture == "" {
		return home
	}
	b, err := os.ReadFile(filepath.Join("..", "..", "agentctl", "agent", "codex", "testdata", fixture))
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := team.AccountConfigDir(home, "cx")
	if err != nil {
		t.Fatal(err)
	}
	day := filepath.Join(cfg, "sessions", "2026", "12", "14")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(day, "rollout-x.jsonl"), b, 0o600); err != nil {
		t.Fatal(err)
	}
	return home
}

// A codex account is read from its own rollout, asking no process: its windows as the vendor gave them, a window past its reset as empty,
// and an account with no rollout yet as no reading at all.
func TestACodexAccountIsReadFromItsRollout(t *testing.T) {
	home := codexAccount(t, "rollout-wall.jsonl")
	if !usage.Metered(home, "cx") {
		t.Fatal("a codex account is unmetered")
	}
	at := int64(1797207906)
	m := &Meter{Home: home, Now: func() time.Time { return time.Unix(at, 0) }, Open: nil}
	r, refused := m.Read(context.Background(), "cx")
	if r == nil || refused || r.At != at || len(r.Windows) != 2 || *r.Windows[0].Pct != 100 || r.Windows[0].Minutes != 300 ||
		r.Windows[0].Reset != 1797211506 || *r.Windows[1].Pct != 40 || r.Windows[1].Minutes != 10080 {
		t.Fatalf("%+v %v", r, refused)
	}
	m.Now = func() time.Time { return time.Unix(1797211506, 0) }
	if r, _ := m.Read(context.Background(), "cx"); r == nil || *r.Windows[0].Pct != 0 || r.Windows[0].Reset != 0 || *r.Windows[1].Pct != 40 {
		t.Fatalf("past its reset: %+v", r)
	}
	if r, refused := (&Meter{Home: codexAccount(t, "")}).Read(context.Background(), "cx"); r != nil || refused {
		t.Fatalf("no rollout: %+v %v", r, refused)
	}
}
