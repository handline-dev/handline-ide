package hlclient

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
)

// hl device join takes the browser link device.pair gives and a handline:// one, and trusts a link as the apps do: a certificate
// fingerprint, a Tailscale name or loopback; any other is refused with the apps' sentence.
func TestAPairingLinkIsTrustedAsTheAppsTrustOne(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	for _, c := range []struct{ link, addr, code, fp string }{
		{"https://mac.tail1.ts.net:7443/#pair=AB-CD", "mac.tail1.ts.net:7443", "AB-CD", ""},
		{"http://mac.tail1.ts.net:7443/#pair=AB-CD", "mac.tail1.ts.net:7443", "AB-CD", ""},
		{"https://192.168.0.5:7443/#pair=AB-CD&fp=" + strings.ToUpper(fp), "192.168.0.5:7443", "AB-CD", fp},
		{"http://127.0.0.1:7443/#pair=X", "127.0.0.1:7443", "X", ""},
		{" handline://pair?host=192.168.0.5%3A7443&code=X&fp=" + fp + "\n", "192.168.0.5:7443", "X", fp},
		{"handline://pair?host=box.tail1.ts.net.%3A7443&code=X", "box.tail1.ts.net.:7443", "X", ""},
	} {
		addr, code, gotFP, err := ParseLink(c.link)
		if err != nil || addr != c.addr || code != c.code || gotFP != c.fp {
			t.Errorf("%s: %s %s %s %v", c.link, addr, code, gotFP, err)
		}
	}
	for link, says := range map[string]string{
		"https://192.168.0.5:7443/#pair=X":                   "is not a Tailscale name (*.ts.net), so it cannot be trusted",
		"http://100.64.0.1:7443/#pair=X":                     "is not a Tailscale name (*.ts.net), so it cannot be trusted",
		"handline://pair?host=192.168.0.5%3A7443&code=X":     "is not a Tailscale name (*.ts.net), so it cannot be trusted",
		"https://mac.tail1.ts.net:7443/":                     "names no host or no code",
		"https://192.168.0.5:7443/#pair=X&fp=12":             "not a sha256 fingerprint",
		"ftp://mac.tail1.ts.net/#pair=X":                     "not a pairing link",
		"https://mac.tail1.ts.net.evil.example:7443/#pair=X": "cannot be trusted",
	} {
		if _, _, _, err := ParseLink(link); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v", link, err)
		}
	}
}

// A link that carries the relay is a link even at a door it cannot trust: the master's key is what the join trusts there, and the door
// is not dialled.
func TestALinkWithTheRelayIsReadAtADoorThatCannotBeTrusted(t *testing.T) {
	l, err := ReadLink("https://192.168.0.5:7443/#pair=X&nk=KEY&tk=TK&as=https%3A%2F%2Facct.example")
	if err != nil || l.Direct || l.Code != "X" || l.MasterKey != "KEY" || l.Ticket != "TK" || l.AccountServer != "https://acct.example" {
		t.Fatalf("%+v %v", l, err)
	}
	if l, err := ReadLink("http://127.0.0.1:7443/#pair=X&nk=KEY&tk=TK"); err != nil || !l.Direct || l.Addr != "127.0.0.1:7443" {
		t.Fatalf("%+v %v", l, err)
	}
	if _, err := ReadLink("https://192.168.0.5:7443/#pair=X&nk=KEY"); err == nil {
		t.Fatal("a link with a key and no ticket was read at a door it cannot trust")
	}
}

// A pairing link's relay is taken only at an account server this install uses already: a link that names another is refused before
// that server is asked anything, while one this install is set to or signed in at, and a test's on loopback, are asked for the token.
func TestAPairingLinkBringsNoAccountServerIn(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_ACCOUNT_SERVER", "")
	asked := 0
	count := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		http.Error(w, `{"error":"invalid_ticket"}`, 400)
	})
	other, local := httptest.NewTLSServer(count), httptest.NewServer(count)
	defer other.Close()
	defer local.Close()
	link := func(as string) string {
		return "handline://pair?host=192.168.0.5%3A7443&code=X&nk=" + relay.EncodeKey(make([]byte, 32)) + "&tk=TK&as=" + url.QueryEscape(as)
	}
	const refused, redeemed = "the pairing link cannot be used: a link may not name", "the pairing link's relay ticket"
	join := func(link string, known ...string) string {
		_, err := Join(t.TempDir(), link, "far", "server", "n-far", "", known...)
		if err == nil {
			t.Fatalf("%s joined", link)
		}
		return err.Error()
	}
	web := "https://192.168.0.5:7443/#nk=" + relay.EncodeKey(make([]byte, 32)) + "&tk=TK&pair=X"
	for _, l := range []string{link(other.URL), link(strings.Replace(other.URL, "127.0.0.1", "LOCALHOST", 1)),
		web + "&as=" + url.QueryEscape(other.URL), web + "&%2561s=" + other.URL, web + "%26as%3D" + other.URL} { // a web link's fragment is decoded twice
		if said := join(l); !strings.Contains(said, refused) {
			t.Errorf("%s: %s", l, said)
		}
	}
	if said := join(link("http://evil.example")); !strings.Contains(said, "reached over https") {
		t.Errorf("plain http elsewhere: %s", said)
	}
	if asked != 0 {
		t.Fatalf("an account server a link brought in was asked %d times", asked)
	}
	if said := join(link(other.URL), other.URL); !strings.Contains(said, redeemed) {
		t.Errorf("one this install is signed in at from another home: %s", said)
	}
	home := t.TempDir()
	t.Cleanup(func() { _ = accountsrv.Forget(home) })
	if err := accountsrv.Save(home, accountsrv.Kept{Server: other.URL, Device: "d", Key: "k"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Join(home, link(other.URL), "far", "server", "n-far", ""); err == nil || !strings.Contains(err.Error(), redeemed) {
		t.Errorf("one this home is signed in at: %v", err)
	}
	t.Setenv("HANDLINE_ACCOUNT_SERVER", other.URL)
	if said := join(link(other.URL)); !strings.Contains(said, redeemed) {
		t.Errorf("the one this install is set to: %s", said)
	}
	if said := join(link(local.URL)); !strings.Contains(said, redeemed+": account server: invalid_ticket") || asked != 1 {
		t.Errorf("a test's on loopback, asked %d times: %s", asked, said)
	}
}

// An invite's fragment is read as the invite page reads it, decoded once: an as hidden under a second encoding is no account server
// here either, and one written plainly or under one encoding is read, to be refused where it is used.
func TestAnInviteFragmentIsDecodedOnce(t *testing.T) {
	for link, want := range map[string]Invite{
		"https://handline.dev/join/tk1#from=Sam+Lee&cluster=100%25&as=https%3A%2F%2Fevil.example": {"tk1", "Sam Lee", "100%", "https://evil.example"},
		"https://handline.dev/join/tk1#%61s=https://evil.example":                                 {"tk1", "", "", "https://evil.example"},
		"https://handline.dev/join/tk1#%2561s=https://evil.example":                               {Ticket: "tk1"},
		"https://handline.dev/join/tk1#from=x%26as%3Dhttps://evil.example":                        {Ticket: "tk1", From: "x&as=https://evil.example"},
		"https://handline.dev/join/tk1#from=\uae40%26as%3Dhttps://evil.example":                   {Ticket: "tk1", From: "\uae40&as=https://evil.example"},
		"https://handline.dev/join/tk1#from=x%2526as%253Dhttps://evil.example":                    {Ticket: "tk1", From: "x%26as%3Dhttps://evil.example"},
	} {
		if in, err := ReadInvite(link); err != nil || in != want {
			t.Errorf("%s: %+v %v", link, in, err)
		}
	}
}

// A new sign-in with an invite goes only to an account server this install uses already; the one its link names otherwise is asked
// nothing, and the sign-in is refused.
func TestAnInviteBringsNoAccountServerIn(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_ACCOUNT_SERVER", "")
	asked := 0
	count := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked++
		http.Error(w, `{"error":"invalid_invite"}`, 400)
	})
	other, local := httptest.NewTLSServer(count), httptest.NewServer(count)
	defer other.Close()
	defer local.Close()
	signIn := func(fragment string, known ...string) string {
		in, err := ReadInvite("https://handline.dev/join/tk1#" + fragment)
		if err != nil {
			t.Fatalf("%s: %v", fragment, err)
		}
		_, err = SignInInvite(t.TempDir(), in, SignIn{Code: "c", Verifier: "v"}, "ios", known...)
		if err == nil {
			t.Fatalf("%s signed in", fragment)
		}
		return err.Error()
	}
	for _, f := range []string{"as=" + other.URL, "as=" + url.QueryEscape(other.URL), "%61s=" + other.URL, "from=x&as=" + other.URL} {
		if said := signIn(f); !strings.Contains(said, "a link may not name an account server") {
			t.Errorf("%s: %s", f, said)
		}
	}
	if asked != 0 {
		t.Fatalf("an account server an invite brought in was asked %d times", asked)
	}
	if said := signIn("as="+url.QueryEscape(other.URL), other.URL); !strings.Contains(said, "cannot reach the account server") {
		t.Errorf("one this install is signed in at: %s", said)
	}
	if said := signIn("as=" + url.QueryEscape(local.URL)); !strings.Contains(said, "invalid_invite") || asked != 1 {
		t.Errorf("a test's on loopback, asked %d times: %s", asked, said)
	}
}

// A join goes on while the home's sign-out is still owed: its record stays, for the runner to ask for the place once that is done.
func TestKeepRelayLeavesASignOutStillOwed(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	if err := accountsrv.Save(home, accountsrv.Kept{Server: "https://account.test", Device: "d1", Key: "k1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := accountsrv.SignOut(home); err != nil {
		t.Fatal(err)
	}
	place := map[string]any{"server": "https://account.test", "device": "d2", "key": "k2"}
	if err := KeepRelay(home, "", place); err != nil {
		t.Fatal(err)
	}
	if got := accountsrv.GrantStanding(home).State; got != accountsrv.StateSigningOut {
		t.Fatalf("the sign-out still owed was dropped: %s", got)
	}
}
