package housekeeping

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/storetest"
)

func TestTheLoginWatchKeepsOnlyAccountFailureWarnings(t *testing.T) {
	home := t.TempDir()
	dir := teamtest.AccountDir(t, home, "alpha")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	q, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	now := time.Now().Unix()
	at := now + 1000 // after any credential in the fixture
	stall := func(errType string, since int64) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, "login_expired.json"), []byte(fmt.Sprintf(`{"why":"x","error":%q,"at":%d}`, errType, since)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	watch := &LoginWatch{Home: home}
	check := func(want db.LoginNeed) {
		t.Helper()
		if err := watch.Check(q, now); err != nil {
			t.Fatal(err)
		}
		now += LoginCheckEveryS
		value, found, err := db.Meta(q, db.LoginNeedPrefix+"alpha")
		need, valid := db.ReadLoginNeed(value)
		if err != nil || found != (want.Unusable != "") || found && (!valid || need != want) {
			t.Fatalf("warning = %q, want %+v (%v)", value, want, err)
		}
	}
	check(db.LoginNeed{})
	if err := db.SetLoginNeed(q, "alpha", db.LoginNeed{Since: now - 100}); err != nil {
		t.Fatal(err)
	}
	stall("authentication_failed", at)
	check(db.LoginNeed{})
	stall("billing_error", at)
	billing := db.LoginNeed{Since: at, Unusable: "billing_error"}
	check(billing)
	if _, err := q.Exec("UPDATE meta SET updated = 0 WHERE name = ?", db.LoginNeedPrefix+"alpha"); err != nil {
		t.Fatal(err)
	}
	check(billing)
	var updated float64
	if err := q.QueryRow("SELECT updated FROM meta WHERE name = ?", db.LoginNeedPrefix+"alpha").Scan(&updated); err != nil || updated != 0 {
		t.Fatalf("an unchanged warning was written again: %v %v", updated, err)
	}
	stall("verification_required", at+1)
	check(db.LoginNeed{Since: at, Unusable: "verification_required"})
	if err := usage.SetAccount(q, "alpha", map[string]any{"sub_end": "2020-01-01", "month_cycle": true}); err != nil {
		t.Fatal(err)
	}
	check(db.LoginNeed{})
}
