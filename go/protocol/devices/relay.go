package devices

import (
	"errors"
	"net/url"

	"github.com/handline/handline/go/protocol/rpc"
)

// Relay is what the daemon adds to pairing and joining while this master is signed in at the account server, so a device elsewhere
// joins and dials over the relay (docs/relay.md, Between devices).
type Relay struct {
	// Link is what a pairing link adds: the master's public key (nk), a one-time ticket (tk) and the account server when it is not
	// Handline's (as); false when this master is not signed in, and the link is as before.
	Link func() (url.Values, bool)
	// Enroll registers device d, whose public key is encPub, at the account server (again when renew) and answers what the device
	// keeps: the account server, the device's id there, its key when one was made now, and the owner machines' public keys. nil
	// with no error when this master is not signed in.
	Enroll func(d Device, encPub string, renew bool) (map[string]any, error)
}

// renewKey has enroll register a device again with a new key; keepKey keeps the registration it has.
const renewKey, keepKey = true, false

// allowRelay lets code be redeemed through the relay as well as at its door.
func (m *Manager) allowRelay(code string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if live := m.codes[hashOf(code)]; live != nil && len(live.ips) > 0 {
		live.ips = append(live.ips, rpc.RelayDoor)
	}
}

// relayLink is link with what the relay needs added, and whether it was.
func (m *Manager) relayLink(code, link string) (string, bool) {
	if m.Relay == nil || m.Relay.Link == nil {
		return link, false
	}
	q, ok := m.Relay.Link()
	if !ok {
		return link, false
	}
	m.allowRelay(code)
	return link + "&" + q.Encode(), true
}

// enroll is Relay.Enroll when there is one; nil when there is none, or this master is not signed in.
func (m *Manager) enroll(d Device, encPub string, renew bool) (map[string]any, error) {
	if m.Relay == nil || m.Relay.Enroll == nil || encPub == "" {
		return nil, nil
	}
	return m.Relay.Enroll(d, encPub, renew)
}

// registerRelay adds device.relay: a paired device's own call for its place on the relay, which registers it at the account server the
// first time (a device paired before its master signed in) and gives it the owner machines' keys each time. It waits on the account server, beside the calls a runner's link carries for its
// agents, and only a registration leaves an event, as a runner with no place asks each minute.
func registerRelay(s *rpc.Server, m *Manager) {
	s.Register("device.relay", rpc.Method{Unkept: true, Waits: true, OwnEvent: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := c.Caller.Info["device"].(string)
		if id == "" {
			return nil, rpc.Refused("device.relay is a paired device's own call: this connection is no device", "device", "")
		}
		pub, _ := p["enc_pub"].(string)
		if pub == "" {
			return nil, rpc.BadRequestError("enc_pub is the device's public key, base64url", "enc_pub", rpc.InvalidParams)
		}
		renew, _ := p["renew"].(bool)
		if m == nil {
			return map[string]any{"relay": nil}, nil
		}
		d, ok, err := m.device(id)
		if err != nil {
			return nil, err
		}
		if !ok || d.ID != id {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		if d.EncPub != pub {
			if err := m.store.SetEncPub(id, pub); err != nil {
				return nil, err
			}
		}
		r, err := m.enroll(d, pub, renew)
		if e := (*rpc.Error)(nil); err != nil && !errors.As(err, &e) { // said to the runner, which logs it once, not here each minute
			return nil, &rpc.Error{RPCCode: rpc.Internal, Code: "internal", Message: err.Error()}
		} else if err != nil {
			return nil, err
		}
		if r["key"] != nil {
			rid, _ := p["request_id"].(string)
			if err := c.RecordWrite("device.relay", rid); err != nil {
				return nil, err
			}
		}
		if r == nil {
			return map[string]any{"relay": nil}, nil
		}
		return map[string]any{"relay": r}, nil
	}})
}
