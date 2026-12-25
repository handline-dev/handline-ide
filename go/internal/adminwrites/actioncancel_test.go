package adminwrites

import (
	"path/filepath"
	"strconv"
	"testing"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/internal/actioncancel"
)

// cancelRig is a rig whose login cancel is registered for action.cancel.
func cancelRig(t *testing.T) *rig {
	t.Helper()
	r := newRig(t)
	bin, err := filepath.Abs("testdata/claude-login")
	if err != nil {
		t.Fatal(err)
	}
	r.e.Logins = &weblogin.Manager{Home: r.home, Lookup: func(string) (string, error) { return bin, nil }}
	t.Cleanup(r.e.Logins.Close)
	r.e.Cancels = &actioncancel.Registry{}
	Register(r.srv, r.e)
	actioncancel.Register(r.srv, r.e.DB, r.e.Cancels)
	return r
}

func TestActionCancelCancelsARunningLoginAndAnswersAnEndedOneSettled(t *testing.T) {
	r := cancelRig(t)
	r.result(r.one("account.login", `{"account":"main","request_id":"a1"}`))
	row, found, err := actions.RunningFor(r.e.DB, actions.KindLogin, "main")
	if err != nil || !found || !row.Cancellable || row.Listed()["cancellable"] != true {
		t.Fatalf("a login runs cancellable: %+v %v %v", row, found, err)
	}
	if r.code(r.one("action.cancel", `{"id":9999,"request_id":"a2"}`)) != "not_found" {
		t.Fatal("an action that is none")
	}
	if res := r.result(r.one("action.cancel", `{"id":`+itoa(row.ID)+`,"request_id":"a3"}`)); res["accepted"] != true {
		t.Fatalf("the cancel: %v", res)
	}
	if l := r.e.Logins.Of("main"); l == nil || l.State != weblogin.Cancelled {
		t.Fatalf("the login was not cancelled: %+v", l)
	}
	// The daemon ends the row as the login moves; here it is ended as it does.
	if ended, err := actions.End(r.e.DB, row.ID, actions.Cancelled, "The login was cancelled.", 5); err != nil || !ended {
		t.Fatal(ended, err)
	}
	if m := r.one("action.cancel", `{"id":`+itoa(row.ID)+`,"request_id":"a4"}`); !isSettled(r, m, "cancelled", askedEnd) {
		t.Fatalf("a cancel of one that was cancelled: %v", m)
	}
	done, _, _ := actions.Begin(r.e.DB, actions.KindLogin, "main", "", "waiting", nil, 6, actions.Cancellable())
	_, _ = actions.End(r.e.DB, done.ID, actions.Done, "Logged in.", 7)
	if m := r.one("action.cancel", `{"id":`+itoa(done.ID)+`,"request_id":"a5"}`); !isSettled(r, m, "done", otherEnd) {
		t.Fatalf("a cancel of one that finished: %v", m)
	}
}

func TestActionCancelRefusesARunningActionThatCannotBeCancelled(t *testing.T) {
	r := cancelRig(t)
	row, _, err := actions.Begin(r.e.DB, actions.KindLogin, "main", "", "waiting", map[string]any{"login_id": "x"}, 1)
	if err != nil {
		t.Fatal(err)
	}
	m := r.one("action.cancel", `{"id":`+itoa(row.ID)+`,"request_id":"b1"}`)
	if r.code(m) != "refused" || m["error"].(map[string]any)["data"].(map[string]any)["gate"] != "state" {
		t.Fatalf("a running action that is not cancellable: %v", m)
	}
	if err := actions.SetCancellable(r.e.DB, row.ID, actions.CanCancel); err != nil {
		t.Fatal(err)
	}
	if m := r.one("action.cancel", `{"id":`+itoa(row.ID)+`,"request_id":"b2"}`); !isSettled(r, m, "ended", askedEnd) {
		t.Fatalf("a login the manager does not know has ended: %v", m)
	}
	if r.code(r.one("action.cancel", `{"request_id":"b3"}`)) != "bad_request" {
		t.Fatal("id is required")
	}
}

func TestActionCancelCancelsAGitHubConnectionOfItsOwnPerson(t *testing.T) {
	r := cancelRig(t)
	bin, err := filepath.Abs("../../accounts/ghlogin/testdata/gh")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", t.TempDir())
	r.e.GitHub = &ghlogin.Manager{Home: r.e.Home, GH: bin}
	t.Cleanup(r.e.GitHub.Close)
	Register(r.srv, r.e)
	r.result(r.one("github.connect", `{"request_id":"g1"}`))
	rows, err := actions.Of(r.e.DB, actions.KindGitHub, actions.Running)
	if err != nil || len(rows) != 1 || !rows[0].Cancellable {
		t.Fatalf("a connection runs cancellable: %+v %v", rows, err)
	}
	row := rows[0]
	if res := r.result(r.one("action.cancel", `{"id":`+itoa(row.ID)+`,"request_id":"g2"}`)); res["accepted"] != true {
		t.Fatalf("the cancel: %v", res)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }
