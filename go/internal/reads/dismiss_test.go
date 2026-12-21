package reads

import (
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/internal/prefs"
)

func dismiss(t *testing.T, e *Env, id string) error {
	t.Helper()
	now, err := e.WarningSinces()
	if err != nil {
		t.Fatal(err)
	}
	was, err := e.WarningAbout(id)
	if err != nil {
		t.Fatal(err)
	}
	tx, err := e.DB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := prefs.Dismiss(tx, "p1", id, now, was); err != nil {
		return err
	}
	return tx.Commit()
}

func accountStall(t *testing.T, e *Env, since int64) {
	t.Helper()
	if err := db.SetLoginNeed(e.DB, "alpha", db.LoginNeed{Since: since, Unusable: "verification_required"}); err != nil {
		t.Fatal(err)
	}
}

// A dismissed warning stays gone while its cause lasts, and the same warning raised again is a new row.
func TestADismissedWarningStaysGoneUntilItsCauseBeginsAgain(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	if err := dismiss(t, e, "login:alpha"); err == nil {
		t.Fatal("a warning the founder does not have was dismissed")
	}
	accountStall(t, e, 100)
	if err := dismiss(t, e, "login:alpha"); err != nil {
		t.Fatal(err)
	}
	if d := requestsViewOf(t, e, nil)["decided"].([]map[string]any); len(d) != 1 || d[0]["warning"].(map[string]any)["answer"] != db.AnswerDismissed {
		t.Fatalf("a dismissal left no decision: %v", d)
	}
	if err := dismiss(t, e, "login:alpha"); err != nil {
		t.Fatal(err)
	}
	if d := requestsViewOf(t, e, nil)["decided"].([]map[string]any); len(d) != 1 {
		t.Fatalf("a second dismissal is a second decision: %v", d)
	}
	gone := func(why string) {
		t.Helper()
		if r := answerRow(t, e, "machine", "login:alpha"); r != nil {
			t.Fatalf("%s: %v", why, r)
		}
		if items, count, err := e.ForYou(); err != nil || count != 0 {
			t.Fatalf("%s: for_you %v %d %v", why, items, count, err)
		}
	}
	gone("dismissed")
	accountStall(t, e, 100) // the watch keeps the need, as on every tick and every start
	gone("the cause still holds")
	if err := db.ClearMeta(e.DB, db.LoginNeedPrefix+"alpha"); err != nil {
		t.Fatal(err)
	}
	accountStall(t, e, 200)
	if r := answerRow(t, e, "machine", "login:alpha"); r == nil {
		t.Fatal("the login needed again did not come back")
	}
}

// An unusable-account warning comes back when the reason changes within the same stall.
func TestADismissedAccountWarningComesBackWhenTheReasonChanges(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	accountStall(t, e, 100)
	if err := dismiss(t, e, "login:alpha"); err != nil {
		t.Fatal(err)
	}
	if err := db.SetLoginNeed(e.DB, "alpha", db.LoginNeed{Since: 100, Unusable: "billing_error"}); err != nil {
		t.Fatal(err)
	}
	if r := answerRow(t, e, "machine", "login:alpha"); r == nil {
		t.Fatal("the worse warning stayed hidden")
	}
}

func TestExistingBillingDismissalStillMatchesAnAccountWithNoRoom(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	run(t, e, "INSERT INTO accounts(name, owner, created_at, folder) VALUES('alpha', 'p1', 0, 'alpha')")
	run(t, e, "INSERT INTO agent_state(agent, state, updated, account, terminal, stall_kind) VALUES(?, 'STALLED', 1, 'alpha', 'pane', 'login')",
		teamtest.Key(t, e.Home, "worker"))
	if err := db.SetNoRoom(e.DB, "alpha", db.NoRoom{Since: 110, Kind: "login", Room: "no other account"}); err != nil {
		t.Fatal(err)
	}
	if err := db.SetLoginNeed(e.DB, "alpha", db.LoginNeed{Since: 100, Unusable: "billing_error"}); err != nil {
		t.Fatal(err)
	}
	const id = "login:alpha"
	want := "Account alpha cannot be used: billing_error. Its agents are stopped: no other account has room (no other account)."
	if row := answerRow(t, e, "machine", id); row == nil || row["title"] != want {
		t.Fatalf("billing warning lost its capacity detail: %v", row)
	}
	const previous = "1970-01-01T00:01:40Z billing_error noroom:login"
	if err := db.SetMeta(e.DB, db.DismissedPrefix+id, previous); err != nil {
		t.Fatal(err)
	}
	if row := answerRow(t, e, "machine", id); row != nil {
		t.Fatalf("previously dismissed billing warning returned: %v", row)
	}
}
