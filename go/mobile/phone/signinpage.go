package phone

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
)

// signInWait is how long a sign-in page waits for the browser: the person may pick an account or sign in to the provider first.
const signInWait = 5 * time.Minute

// SignInPage is a sign-in with a provider through a browser (docs/account-server.md, loopback): the native side shows URL in the
// system's sign-in sheet, and Code waits for the one-time code the account server sends back to this phone's own listener.
type SignInPage struct {
	url      string
	verifier string // the PKCE verifier of the challenge in url
	srv      *http.Server
	got      chan string // the code, "" when the person did not sign in
	stop     chan struct{}
	once     sync.Once
}

// InviteSignInPage starts a sign-in with provider (google or github) at the account server of the invite link, which is Handline's or
// one this phone is signed in at already: a link brings none in.
func (c *Client) InviteSignInPage(link, provider string) (*SignInPage, error) {
	in, _, err := readInvite(link)
	if err != nil {
		return nil, err
	}
	server, err := accountsrv.LinkServer(in.AccountServer, c.signedInAt()...)
	if err != nil {
		return nil, err
	}
	return startSignInPage(server, provider)
}

func startSignInPage(server, provider string) (*SignInPage, error) {
	if provider != "google" && provider != "github" {
		return nil, fmt.Errorf("no sign-in with %q", provider)
	}
	route, state := random(16), random(24)
	base := strings.TrimRight(server, "/")
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	verifier, challenge := accountsrv.PKCE()
	p := &SignInPage{verifier: verifier, got: make(chan string, 1), stop: make(chan struct{})}
	p.srv = &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if r.URL.Path != "/"+route || q.Get("state") != state {
			http.NotFound(w, r)
			return
		}
		code := q.Get("code")
		page := "done"
		if code == "" {
			page = "failed"
		}
		// The browser goes on to the account server's own page, so every sign-in page looks the same.
		http.Redirect(w, r, base+"/v1/signin/"+page, http.StatusFound)
		select {
		case p.got <- code:
		default:
		}
	})}
	go func() { _ = p.srv.Serve(ln) }()
	back := fmt.Sprintf("http://%s/%s", ln.Addr(), route)
	p.url = fmt.Sprintf("%s/v1/signin/%s?%s", base, provider, url.Values{"redirect_uri": {back}, "state": {state},
		"code_challenge": {challenge}, "code_challenge_method": {"S256"}}.Encode())
	return p, nil
}

func random(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// URL is the page to show.
func (p *SignInPage) URL() string { return p.url }

// Verifier is the PKCE verifier InviteSignIn redeems Code's code with.
func (p *SignInPage) Verifier() string { return p.verifier }

// Code waits for the browser to come back: the one-time code, an error when the person did not sign in, Stop was called, or the wait
// passed. The listener ends with it.
func (p *SignInPage) Code() (string, error) {
	defer p.Stop()
	t := time.NewTimer(signInWait)
	defer t.Stop()
	select {
	case code := <-p.got:
		if code == "" {
			return "", errors.New("not signed in")
		}
		return code, nil
	case <-p.stop:
		return "", errors.New("the sign-in was closed")
	case <-t.C:
		return "", errors.New("the sign-in timed out")
	}
}

// Stop ends the wait and the listener: the person closed the sign-in sheet.
func (p *SignInPage) Stop() {
	p.once.Do(func() {
		close(p.stop)
		go func() { // after the page's own answer is written
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = p.srv.Shutdown(ctx)
		}()
	})
}
