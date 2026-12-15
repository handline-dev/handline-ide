package browser

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/screenpipe"
)

// passkeyPage asks for a passkey (#ask), takes the ask back (#abort), and offers one in a sign-in field's suggestions (#suggest).
const passkeyPage = `<button id=ask onclick="window.ac = new AbortController(); navigator.credentials.create({signal: ac.signal,
publicKey: {rp: {name: 'x'}, user: {id: new Uint8Array(8), name: 'u', displayName: 'u'}, challenge: new Uint8Array(16),
pubKeyCredParams: [{type: 'public-key', alg: -7}]}}).catch(() => {})">ask</button>
<button id=abort onclick="ac.abort()">abort</button>
<button id=suggest onclick="navigator.credentials.get({mediation: 'conditional', publicKey: {challenge: new Uint8Array(16)}}).catch(() => {})">suggest</button>`

// waiting and settled are whether a page waits on a passkey request.
const waiting, settled = true, false

// noWindow is a browser with no window shown.
const noWindow = false

// A page's passkey request that has not settled is told to a watch of the page as it starts and settles, and to the agent's next command, and
// one offered in a sign-in field's suggestions is not; leaving the page ends it.
func TestAPendingPasskeyRequestIsToldToTheWatchAndTheAgent(t *testing.T) {
	t.Skip("passkey notes are off (passkeyNotes); drop this skip when they are turned back on")
	engine := testEngine(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte(passkeyPage))
	}))
	defer srv.Close()
	site := strings.Replace(srv.URL, "127.0.0.1", "localhost", 1) // a page on an address, not a name, may not ask
	dir := t.TempDir()
	b, err := Ensure(dir, engine, noWindow)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(dir)
	cmd := func(do func(p *Page) error) *Page {
		t.Helper()
		p, err := b.Page()
		if err != nil {
			t.Fatal(err)
		}
		defer p.Close()
		if err := do(p); err != nil {
			t.Fatal(err)
		}
		if err := p.Settle(); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cmd(func(p *Page) error { _, err := p.Open(site); return err })
	told := make(chan bool, 16)
	cast, err := OpenCast(dir)
	if err != nil {
		t.Fatal(err)
	}
	cast.Passkeys(func(p bool) { told <- p })
	if err := cast.Start(func(screenpipe.Frame) {}, func() {}); err != nil {
		t.Fatal(err)
	}
	defer cast.Stop()
	watch := func(want bool, why string) {
		t.Helper()
		select {
		case got := <-told:
			if got != want {
				t.Fatalf("%s: the watch was told %v", why, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: the watch was told nothing", why)
		}
	}
	watch(settled, "at the start")
	if p := cmd(func(p *Page) error { return click(p, "#ask") }); !p.Passkey {
		t.Fatal("the agent is not told the page waits on a passkey")
	}
	watch(waiting, "a request")
	if p := cmd(func(*Page) error { return nil }); !p.Passkey {
		t.Fatal("the agent's next command is not told the page still waits")
	}
	cmd(func(p *Page) error { return click(p, "#abort") })
	watch(settled, "a request taken back")
	cmd(func(p *Page) error { return click(p, "#ask") })
	watch(waiting, "a request again")
	if p := cmd(func(p *Page) error { _, err := p.Open(site + "/next"); return err }); p.Passkey {
		t.Fatal("a page left still waits")
	}
	watch(settled, "the page left")
	if p := cmd(func(p *Page) error { return click(p, "#suggest") }); p.Passkey { // last: Chrome refuses a request while it waits
		t.Fatal("a passkey offered in the suggestions waits on nobody")
	}
}

// The app's web tab runs the same page script, kept in its own source (apps/electron/src/web-passkey.ts).
func TestTheWebTabNotesPasskeysWithTheSameScript(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "apps", "electron", "src", "web-passkey.ts"))
	if err != nil {
		t.Fatal(err)
	}
	app := strings.ReplaceAll(string(src), "${PASSKEY_BINDING}", passkeyBinding)
	if !strings.Contains(app, "PASSKEY_SCRIPT = `"+passkeyScript+"`") || !strings.Contains(app, "PASSKEY_BINDING = '"+passkeyBinding+"'") {
		t.Fatal("the web tab's passkey script is not the agent browser's")
	}
}
