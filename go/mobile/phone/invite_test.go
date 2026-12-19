package phone

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/kit/joined"
)

func (m *master) invite() string {
	m.t.Helper()
	m.ask("person.rename", map[string]any{"name": "Sam Lee"})
	l, _ := m.ask("person.invite", map[string]any{"role": "member"})["link"].(string)
	if !strings.Contains(l, "/join/") {
		m.t.Fatalf("no invite link: %q", l)
	}
	return l
}

// An invited person signs the phone in with the link, which is kept, so asked again with no code it answers the same email; the join
// with their name lists the cluster, picked, reaches the master over the relay as their device, and the same link joins nothing twice.
func TestAPhoneJoinsByAnInviteAsThePerson(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	link := m.invite()
	if email, err := c.InviteSignIn(link, "", ""); err != nil || email != "" {
		t.Fatalf("no sign-in kept yet: %q %v", email, err)
	}
	if _, err := c.InviteJoin(link, "Mina", "Mina's iPhone"); err == nil {
		t.Fatal("joined with no sign-in")
	}
	email, err := c.InviteSignIn(link, "browser-code", "verifier")
	if err != nil || email == "" {
		t.Fatalf("sign-in: %q %v", email, err)
	}
	if again, err := c.InviteSignIn(link, "", ""); err != nil || again != email {
		t.Fatalf("the kept sign-in: %q %v", again, err)
	}
	id, err := c.InviteJoin(link, "Mina", "Mina's iPhone")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.forget(id); _ = keys.Delete(listRoot, listSpace, listName) })
	if list := clusters(t, c); len(list) != 1 || list[0].ID != id || !list[0].Picked {
		t.Fatalf("after the join: %+v", list)
	}
	if mj, _ := joined.Of(id); mj.Addr != "" || len(mj.Keys) == 0 {
		t.Fatalf("an invited phone reaches the master over the relay alone: %+v", mj)
	}
	conn, said := hello(t, c, n)
	if c.way(conn) != relayed || !strings.Contains(said, `"result"`) {
		t.Fatalf("hello by %q: %s", c.way(conn), said)
	}
	people, _ := m.ask("people.list", map[string]any{})["people"].([]any)
	if p, _ := people[len(people)-1].(map[string]any); p["display_name"] != "Mina" {
		t.Fatalf("the invited person: %v", p)
	}
	if again, err := c.InviteJoin(link, "Mina", "Mina's iPhone"); err != nil || again != id || len(clusters(t, c)) != 1 {
		t.Fatalf("the link joined again: %q %v", again, err)
	}
	// The app ended after the master answered and before the list was written: the next try lists what it answered.
	_ = c.edit(func([]cluster) []cluster { return []cluster{} })
	if again, err := c.InviteJoin(link, "Mina", "Mina's iPhone"); err != nil || again != id || len(clusters(t, c)) != 1 || len(m.phones()) != 1 {
		t.Fatalf("a join cut short, tried again: %q %v, %d phones", again, err, len(m.phones()))
	}
	if err := c.InviteDecline(link); err != nil || !kept(id) {
		t.Fatal("declining a link once joined dropped the cluster's sign-in")
	}
}

// A phone that joined by an invite leaves as its person: the board keeps them as removed, and the account server has no device of theirs,
// ended from the phone itself while the master's own asks are refused.
func TestAPhoneJoinedByAnInviteLeavesAsItsPerson(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	link := m.invite()
	if _, err := c.InviteSignIn(link, "browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	id, err := c.InviteJoin(link, "Mina", "Mina's iPhone")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.forget(id); _ = keys.Delete(listRoot, listSpace, listName) })
	k, _ := accountsrv.Load(id)
	person := ""
	for _, d := range m.as.Devices() {
		if d.Key == k.Key {
			person = d.Person
		}
	}
	if person == "" {
		t.Fatalf("the account server has no device of the phone: %+v", m.as.Devices())
	}
	byMaster := func(r *http.Request) bool { return r.Method == http.MethodDelete && r.URL.Path != "/v1/membership" }
	m.as.Fail.Store(&byMaster)
	if told, err := c.Leave(id); err != nil || !told {
		t.Fatalf("the leave reached the master %v (%v)", told, err)
	}
	people, _ := m.ask("people.list", map[string]any{})["people"].([]any)
	if p, _ := people[len(people)-1].(map[string]any); p["display_name"] != "Mina" || p["removed"] != true {
		t.Fatalf("Mina after she left: %v", p)
	}
	if slices.ContainsFunc(m.as.Devices(), func(d accounttest.Device) bool { return d.Person == person }) || kept(id) || len(clusters(t, c)) != 0 {
		t.Fatalf("left, the account server still has %+v", m.as.Devices())
	}
}

// Declining after the sign-in drops what the phone kept for the link.
func TestDecliningAnInviteDropsItsSignIn(t *testing.T) {
	m := startMaster(t)
	c, _ := newPhone()
	link := m.invite()
	if _, err := c.InviteSignIn(link, "browser-code", "verifier"); err != nil {
		t.Fatal(err)
	}
	_, id, _ := readInvite(link)
	if !kept(id) {
		t.Fatal("the sign-in was not kept")
	}
	if err := c.InviteDecline(link); err != nil || kept(id) || keys.of(id) != 0 {
		t.Fatalf("declined, %d entries are left (%v)", keys.of(id), err)
	}
	if _, err := c.InviteSignIn("https://handline.dev/x", "", ""); err == nil {
		t.Fatal("a link that is no invite was taken")
	}
}

func kept(id string) bool {
	_, ok := accountsrv.Load(id)
	return ok
}

// The sign-in page sends the browser to the provider at the account server with this phone's own listener to come back to, which takes
// only its state, answers the code once and sends the browser on to the account server's Signed in page.
func TestASignInPageTakesTheCodeItsBrowserBrings(t *testing.T) {
	if _, err := startSignInPage("https://as.example", "apple"); err == nil {
		t.Fatal("a provider the account server has not was taken")
	}
	p, err := startSignInPage("https://as.example/", "github")
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(p.URL())
	q := u.Query()
	back, _ := url.Parse(q.Get("redirect_uri"))
	if u.Host != "as.example" || u.Path != "/v1/signin/github" || back.Hostname() != "127.0.0.1" || q.Get("state") == "" {
		t.Fatalf("the page: %s", p.URL())
	}
	sum := sha256.Sum256([]byte(p.Verifier()))
	if q.Get("code_challenge_method") != "S256" || q.Get("code_challenge") != base64.RawURLEncoding.EncodeToString(sum[:]) || len(p.Verifier()) != 43 {
		t.Fatalf("the PKCE challenge %q of verifier %q", q.Get("code_challenge"), p.Verifier())
	}
	if got, _ := visit(t, back.String()+"?code=x&state=wrong"); got != http.StatusNotFound {
		t.Fatalf("another state: %d", got)
	}
	if got, to := visit(t, back.String()+"?code=one&state="+q.Get("state")); got != http.StatusFound || to != "https://as.example/v1/signin/done" {
		t.Fatalf("the browser back: %d to %q", got, to)
	}
	if code, err := p.Code(); err != nil || code != "one" {
		t.Fatalf("code %q %v", code, err)
	}
	failed, _ := startSignInPage("https://as.example", "google")
	q = mustQuery(failed.URL())
	if got, to := visit(t, q.Get("redirect_uri")+"?error=access_denied&state="+q.Get("state")); got != http.StatusFound || to != "https://as.example/v1/signin/failed" {
		t.Fatalf("the browser back without a code: %d to %q", got, to)
	}
	if _, err := failed.Code(); err == nil {
		t.Fatal("a sign-in with no code gave a code")
	}
	closed, _ := startSignInPage("https://as.example", "google")
	closed.Stop()
	if _, err := closed.Code(); err == nil {
		t.Fatal("a sign-in closed in the sheet gave a code")
	}
}

// visit asks for u as a browser would, without following a redirect: the status and where it sends the browser.
func visit(t *testing.T, u string) (int, string) {
	t.Helper()
	c := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	r, err := c.Get(u)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	return r.StatusCode, r.Header.Get("Location")
}

func mustQuery(u string) url.Values {
	p, _ := url.Parse(u)
	return p.Query()
}
