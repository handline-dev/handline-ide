package daemon

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// relayPages is the page grant of the token accepted on the current relay link.
// Its deadline ends only page streams, including when an idle link has yet to hear that its token expired.
type relayPages struct {
	changed func()
	mu      sync.Mutex
	grant   context.Context
	cancel  context.CancelFunc
	stopped bool
}

type relayPagesKey struct{}

// connected is called by Keep before serving the link. Keep ends this grant before publishing another one.
func (p *relayPages) connected(token string) func() {
	grant, cancel := context.WithDeadline(context.Background(), relayPagesUntil(token))
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		cancel()
	} else {
		p.grant, p.cancel = grant, cancel
		if grant.Err() == nil {
			// A disconnect and token expiry both cancel this grant. The publisher reads
			// the current state, so cleanup of an old grant cannot report a stale value.
			context.AfterFunc(grant, p.changed)
			p.changed()
		}
	}
	return cancel
}

func (p *relayPages) stop() {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	if p.cancel != nil {
		p.cancel()
	}
}

func (p *relayPages) current() context.Context {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.grant == nil || p.grant.Err() != nil {
		return nil
	}
	return p.grant
}

// relayPagesUntil reads the product entitlement from the owner's token, which the relay has already accepted.
func relayPagesUntil(token string) time.Time {
	version, signed, ok := strings.Cut(token, ".")
	if !ok || version != "v1" {
		return time.Time{}
	}
	payload, signature, ok := strings.Cut(signed, ".")
	if !ok || signature == "" || strings.Contains(signature, ".") {
		return time.Time{}
	}
	raw, err := base64.RawURLEncoding.DecodeString(payload)
	if err != nil {
		return time.Time{}
	}
	var claim struct {
		Pages bool   `json:"pages"`
		Role  string `json:"role"`
		Exp   int64  `json:"exp"`
	}
	if json.Unmarshal(raw, &claim) != nil || claim.Role != "owner" || !claim.Pages || claim.Exp <= 0 {
		return time.Time{}
	}
	return time.Unix(claim.Exp, 0)
}

func (p *relayPages) serve(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		grant := p.current()
		if grant == nil {
			http.Error(w, rpc.SameNetworkOnly, http.StatusForbidden)
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), relayPagesKey{}, grant)))
	}
}
