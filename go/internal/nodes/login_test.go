package nodes

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// A login on another machine is refused, with a plain reason, before anything is asked of it: one never heard, one offline, one of
// another person's. A runner's answers reach weblogin as it takes them: a call it does not know is a Handline too old for it, a login it
// does not know is unknown, and its refusal is told as it is.
func TestALoginElsewhereIsRefusedWithAPlainReason(t *testing.T) {
	r := registry(t)
	now := time.Now()
	r.SetClock(func() time.Time { return now })
	for _, q := range []string{"INSERT OR IGNORE INTO people(id, display_name, role, created_at) VALUES(1, 'Owner', 'owner', 0), (2, 'Member', 'member', 0)",
		"UPDATE nodes SET person = 2 WHERE id = 'n1'"} {
		if _, err := r.DB.Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	reason := func(node string) string {
		_, err := Logins{R: r}.Start(node, "main", "claude")
		var no *weblogin.Refusal
		if !errors.As(err, &no) {
			t.Fatalf("%s: not a refusal: %v", node, err)
		}
		return no.Reason
	}
	if got := reason("n9"); got != "n9 is offline: log in there once it is back" {
		t.Fatal(got)
	}
	if got := reason("n1"); !strings.Contains(got, "is offline") {
		t.Fatal(got)
	}
	r.beats["n1"] = heard{at: now, beat: runner.Beat{Version: "v1"}}
	r.links["n1"] = nil
	if got := reason("n1"); !strings.Contains(got, "another person's machine") {
		t.Fatal(got)
	}
	old := loginErr("box", rpc.BadRequestError("no such method: runner.login.start", "method", rpc.NoSuchMethod))
	if no := (*weblogin.Refusal)(nil); !errors.As(old, &no) || no.Reason != "box runs a Handline too old to log in from here: update it first" {
		t.Fatalf("%v", old)
	}
	if got := loginErr("box", rpc.NotFoundError("no such login")); !errors.Is(got, weblogin.ErrUnknown) {
		t.Fatalf("%v", got)
	}
	said := loginErr("box", rpc.Refused("codex is not installed", "state", ""))
	if no := (*weblogin.Refusal)(nil); !errors.As(said, &no) || no.Reason != "codex is not installed" {
		t.Fatalf("%v", said)
	}
	if other := errors.New("link down"); !errors.Is(loginErr("box", other), other) {
		t.Fatal("another error is kept as it is")
	}
}
