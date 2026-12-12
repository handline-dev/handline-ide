package browser

import (
	"encoding/json"
	"sync"
	"time"
)

// A passkey or security key request (WebAuthn) cannot finish on an agent's page: the app's web tab leaves it pending forever, and a
// person watching the page from another device has no Touch ID or key to give it. The page notes the requests it waits on, so the
// agent and the person watching are told instead of waiting.

// passkeyNotes turns the page's passkey notes on; they are off by the founder's choice.
const passkeyNotes = false

// passkeyBinding is the function a watch of the page gives it, which the page calls with "true" or "false" each time it starts or
// stops waiting on a passkey; a page with no watch has none.
const passkeyBinding = "hlPasskeyNote"

// passkeyScript has the page count its passkey requests that have not settled, and says whether it waits on one. A passkey offered
// in a sign-in field's suggestions (mediation conditional) waits on nobody and is not counted. A page that is left waits on nothing.
const passkeyScript = `(() => {
	let s = window[Symbol.for("hlPasskey")];
	if (!s) {
		s = window[Symbol.for("hlPasskey")] = {pending: 0};
		const tell = () => { const f = window.` + passkeyBinding + `; if (typeof f === "function") f(String(s.pending > 0)); };
		const c = navigator.credentials;
		for (const m of ["get", "create"]) {
			const own = c && c[m];
			if (typeof own !== "function") continue;
			c[m] = function (opts) {
				const p = own.apply(this, arguments);
				if (!opts || !opts.publicKey || opts.mediation === "conditional") return p;
				s.pending++;
				tell();
				const done = () => { s.pending = Math.max(0, s.pending - 1); tell(); };
				p.then(done, done);
				return p;
			};
		}
		addEventListener("pagehide", () => { s.pending = 0; tell(); });
		tell();
	}
	return s.pending > 0;
})()`

// notePasskeys has the page on c note its passkey requests, in this document and each one it loads while c is open; it says whether
// the page waits on one now.
func notePasskeys(c *conn) (bool, error) {
	if _, err := c.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": passkeyScript}); err != nil {
		return false, err
	}
	raw, err := c.call("Runtime.evaluate", map[string]any{"expression": passkeyScript, "returnByValue": true})
	if err != nil {
		return false, err
	}
	var r struct{ Result struct{ Value bool } }
	_ = json.Unmarshal(raw, &r)
	return r.Result.Value, nil
}

// FollowPasskeys tells pending whether the page of b waits on a passkey request now, then each time that changes, until stop or the
// page goes away. pending runs on the reader: it must not wait.
func (b *Browser) FollowPasskeys(pending func(bool)) (stop func(), err error) {
	c, err := b.dialPageOr(false)
	if err != nil {
		return nil, err
	}
	if _, err = c.call("Page.enable", nil); err == nil {
		_, err = c.call("Runtime.addBinding", map[string]any{"name": passkeyBinding})
	}
	if err != nil {
		c.close()
		return nil, err
	}
	now, err := notePasskeys(c)
	if err != nil {
		c.close()
		return nil, err
	}
	pending(now)
	go func() {
		for {
			_ = c.ws.SetReadDeadline(time.Time{})
			var m message
			if c.ws.ReadJSON(&m) != nil {
				return
			}
			switch m.Method {
			case "Page.frameNavigated": // a document left waits on nothing; the next one says when it does
				var e struct {
					Frame struct {
						ParentID string `json:"parentId"`
					} `json:"frame"`
				}
				if json.Unmarshal(m.Params, &e) == nil && e.Frame.ParentID == "" {
					pending(false)
				}
			case "Runtime.bindingCalled":
				var e struct{ Name, Payload string }
				if json.Unmarshal(m.Params, &e) == nil && e.Name == passkeyBinding {
					pending(e.Payload == "true")
				}
			}
		}
	}()
	var once sync.Once
	return func() { once.Do(c.close) }, nil
}

// PasskeyHint is what an agent is told while its page waits on a passkey request.
const PasskeyHint = "the page waits on a passkey or security key, which nobody can give on this browser: ask the person for another " +
	"way to sign in (a password or a code) instead of waiting"
