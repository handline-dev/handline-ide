package adminwrites

import (
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/accounts/termlogin"
)

// windows is a terminal host that opens a window per CreateRun and keeps what it was asked.
type windows struct {
	mu      sync.Mutex
	open    map[string]bool
	command string
	stamp   string
	closed  []string
}

func (w *windows) CreateRun(_, _, agent, _, command string, _ bool) (string, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.command, w.stamp = command, agent
	h := "%" + string(rune('0'+len(w.open)))
	w.open[h] = true
	return h, ""
}

func (w *windows) CloseTerminal(handle string, _ bool) (bool, string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	delete(w.open, handle)
	w.closed = append(w.closed, handle)
	return true, ""
}

func (w *windows) ListTerminals() map[string]bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	out := map[string]bool{}
	for h := range w.open {
		out[h] = true
	}
	return out
}

func loginRig(t *testing.T) (*rig, *windows, *[]string) {
	t.Helper()
	r := newRig(t)
	w := &windows{open: map[string]bool{}}
	var asked []string
	r.e.Logins = &termlogin.Manager{Home: r.home, Self: "self", Local: termlogin.Opener{Host: w, Every: time.Hour,
		Cred: func(string, string) (bool, bool, *float64) { return false, true, nil }},
		Remote: func(node, account, vendor string) (string, error) {
			asked = append(asked, node+" "+account+" "+vendor)
			if node == "old" {
				return "", &termlogin.Refusal{Reason: "old runs a Handline too old to log in from here: update it first"}
			}
			w.mu.Lock()
			w.open[node+":%5"] = true
			w.mu.Unlock()
			return node + ":%5", nil
		}}
	t.Cleanup(r.e.Logins.Close)
	Register(r.srv, r.e)
	return r, w, &asked
}

func TestAccountLoginOpensTheVendorsOwnLoginInAWindow(t *testing.T) {
	r, w, _ := loginRig(t)
	if r.code(r.one("account.login", `{"account":"nobody","request_id":"l0"}`)) != "not_found" {
		t.Fatal("no such account")
	}
	res := r.result(r.one("account.login", `{"account":"main","request_id":"l1"}`))
	id, _ := res["login_id"].(string)
	if res["terminal"] != "%0" || res["state"] != "waiting" || id == "" {
		t.Fatalf("%v", res)
	}
	if !strings.Contains(w.command, "CLAUDE_CONFIG_DIR='") || !strings.HasSuffix(w.command, "'claude' '/login'; exit 0") || w.stamp != termlogin.Stamp {
		t.Fatalf("the window runs %q stamped %q", w.command, w.stamp)
	}
	again := r.result(r.one("account.login", `{"account":"main","request_id":"l1"}`))
	if again["replayed"] != true || again["login_id"] != id || again["terminal"] != "%0" {
		t.Fatalf("a retry gets the same login and its window: %v", again)
	}
	if r.code(r.one("account.login", `{"account":"main","request_id":"l2"}`)) != "refused" {
		t.Fatal("a second login on the account is refused")
	}
}

func TestAccountLoginOnAMachineOpensItThere(t *testing.T) {
	r, _, asked := loginRig(t)
	res := r.result(r.one("account.login", `{"account":"main","machine":"n2","request_id":"m1"}`))
	if res["terminal"] != "n2:%5" || len(*asked) != 1 || (*asked)[0] != "n2 main claude" {
		t.Fatalf("%v %v", res, *asked)
	}
	if l := r.e.Logins.Of("main"); l == nil || l.Machine != "n2" || l.Terminal != "n2:%5" {
		t.Fatalf("%+v", l)
	}
	r.result(r.one("account.login_cancel", `{"login_id":"`+res["login_id"].(string)+`","request_id":"m2"}`))
	if res := r.result(r.one("account.login", `{"account":"main","machine":"self","request_id":"m3"}`)); res["terminal"] != "%0" || len(*asked) != 1 {
		t.Fatalf("this machine's own id logs in here: %v", res)
	}
	r.result(r.one("account.login_cancel", `{"login_id":"`+r.e.Logins.Of("main").ID+`","request_id":"m4"}`))
	m := r.one("account.login", `{"account":"main","machine":"old","request_id":"m5"}`)
	if r.code(m) != "refused" || !strings.Contains(m["error"].(map[string]any)["message"].(string), "too old") {
		t.Fatalf("%v", m)
	}
	if r.code(r.one("account.login", `{"account":"main","machine":"","request_id":"m6"}`)) != "bad_request" {
		t.Fatal("an empty machine is bad")
	}
}

func TestAccountLoginCancelIsIdempotentClosesTheWindowAndKnowsItsIds(t *testing.T) {
	r, w, _ := loginRig(t)
	id := r.result(r.one("account.login", `{"account":"main","request_id":"c1"}`))["login_id"].(string)
	if r.code(r.one("account.login_cancel", `{"login_id":"login_nope","request_id":"c2"}`)) != "not_found" {
		t.Fatal("an id never issued is not found")
	}
	if r.code(r.one("account.login_cancel", `{"request_id":"c3"}`)) != "bad_request" {
		t.Fatal("login_id is required")
	}
	for _, rid := range []string{"c4", "c5"} {
		if r.result(r.one("account.login_cancel", `{"login_id":"`+id+`","request_id":"`+rid+`"}`))["accepted"] != true {
			t.Fatal("cancel is accepted, twice")
		}
	}
	if l := r.e.Logins.Of("main"); l == nil || l.State != termlogin.Cancelled || l.Terminal != "" || len(w.closed) != 1 {
		t.Fatalf("%+v %v", l, w.closed)
	}
	if _, ok := r.result(r.one("account.login", `{"account":"main","request_id":"c6"}`))["terminal"]; !ok {
		t.Fatal("a new login can start after the cancel")
	}
}

func TestALoginOnAMachineEndsWhenItsWindowGoesAsItsRunnerSays(t *testing.T) {
	r, w, _ := loginRig(t)
	r.e.Logins.Local.Every = time.Millisecond
	in := map[string]bool{}
	r.e.Logins.Ended = func(node, handle string) (bool, bool) { w.mu.Lock(); defer w.mu.Unlock(); return in[node+" main"], true }
	for _, c := range []struct {
		node      string
		loggedIn  bool
		wantState string
	}{{"n2", true, termlogin.Done}, {"n3", false, termlogin.Failed}} {
		res := r.result(r.one("account.login", `{"account":"main","machine":"`+c.node+`","request_id":"g-`+c.node+`"}`))
		w.mu.Lock()
		in[c.node+" main"] = c.loggedIn
		delete(w.open, res["terminal"].(string))
		w.mu.Unlock()
		deadline := time.Now().Add(5 * time.Second)
		for r.e.Logins.Of("main").State == termlogin.Waiting && time.Now().Before(deadline) {
			time.Sleep(time.Millisecond)
		}
		if l := r.e.Logins.Of("main"); l.State != c.wantState || l.Terminal != "" {
			t.Fatalf("%s: %+v", c.node, l)
		}
	}
}
