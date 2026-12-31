package devices

import (
	"crypto/hpke"
	"encoding/base64"
	"errors"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// kinds are the Device.kind values a client may name at device.redeem.
var kinds = map[string]bool{"ios": true, "android": true, "web": true, "desktop": true, "mac": true, "server": true}

// nodeID is what a node id may be: the 16 hex digits NodeID makes, with room.
var nodeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// lends are the kinds that lend their machine: they redeem with its node id.
var lends = map[string]bool{"mac": true, "server": true}

// JoinShape is what a joining device says it is, read as device.redeem reads it: a kind this daemon does not know is none, a mac or a
// server names its node id and nothing else does, and only a machine names its hardware (one unreadable is none).
func JoinShape(kind, node, machine string) (string, string, error) {
	if !kinds[kind] {
		kind = "" // a kind this daemon does not know is kept as none, so a newer client still pairs
	}
	if lends[kind] != (node != "") || !nodeID.MatchString(node) && node != "" {
		return "", "", rpc.BadRequestError("node is the machine's node id, given by a mac or a server and by nothing else", "node", rpc.InvalidParams)
	}
	if node == "" || !nodeID.MatchString(machine) {
		machine = "" // only a machine names one; one this daemon cannot read is kept as none
	}
	return kind, machine, nil
}

// PersonOf is the person a caller is: a person's own key, or a device's person; "" for an agent or no one.
func PersonOf(c *rpc.Conn) string {
	switch c.Caller.Kind {
	case "person":
		return c.Caller.Key
	case "device":
		return c.Caller.Person
	}
	return ""
}

// maxPushToken bounds a push token: an APNs token is 64 hex characters, so this is room, not a format.
const maxPushToken = 4096

// Emit puts an event on the devices topic; actor is nil for none. A nil Emit sends none.
type Emit func(typ string, data map[string]any, actor map[string]any, title string)

// Register adds the device methods to a server. m is nil when the daemon has no network listener: there is
// nothing to pair with, and the methods say so.
func Register(s *rpc.Server, m *Manager, emit Emit) {
	if emit == nil {
		emit = func(string, map[string]any, map[string]any, string) {}
	}
	off := func() error { return rpc.Refused("the network listener is off", "network", "") }
	s.Register("device.pair", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if m == nil {
			return nil, off()
		}
		ttl := DefaultTTL
		if v, has := p["ttl_s"]; has {
			n, ok := rpc.AsInt(v)
			if !ok || n < 1 || n > int64(MaxTTL/time.Second) {
				return nil, rpc.BadRequestError("ttl_s is a whole number of seconds from 1 to 600", "ttl_s", rpc.InvalidParams)
			}
			ttl = time.Duration(n) * time.Second
		}
		// name is only a hint for the one who scans the code: the device is listed under the name it redeems with.
		host := ""
		if v, has := p["host"]; has && v != nil { // the founder's pick of address in place of Handline's
			if host, _ = v.(string); host == "" {
				return nil, rpc.BadRequestError("host is one of connection.addresses", "host", rpc.InvalidParams)
			}
		}
		code, expires, door, pairing, ok := m.PairOn(ttl, host, PersonOf(c))
		if !ok && host != "" {
			return nil, rpc.Refused("no door can serve "+host+": choose one of connection.addresses", "network", "")
		} else if !ok {
			return nil, off()
		}
		if m.PairBegan != nil {
			m.PairBegan(pairing, expires)
		}
		link, relayed := m.relayLink(code, WebLink(door, code))
		return map[string]any{"accepted": true, "code": code, "pairing": pairing, "expires_at": expires.UTC().Format("2006-01-02T15:04:05Z"),
			"expires_in_s": int64(ttl / time.Second), "fingerprint": door.Fingerprint, "web_link": link, "relay": relayed,
			"candidates": append([]string{door.Addr}, door.Also...)}, nil
	}})
	s.Register("device.redeem", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		code, ok := p["code"].(string)
		if !ok {
			return nil, rpc.BadRequestError("code is a string", "code", rpc.InvalidParams)
		}
		name, ok := p["name"].(string)
		if !ok || name == "" {
			return nil, rpc.BadRequestError("name is the device's name, a string", "name", rpc.InvalidParams)
		}
		if m == nil {
			return nil, pairingRefused()
		}
		kind, _ := p["kind"].(string)
		node, _ := p["node"].(string)
		machine, _ := p["machine"].(string)
		kind, machine, err := JoinShape(kind, node, machine)
		if err != nil {
			return nil, err
		}
		replaces, _ := p["replaces"].(string)
		pub, _ := p["enc_pub"].(string)
		asked := m.PairingOf(code)
		token, d, pairing, replaced, err := m.RedeemReplacing(Redeeming{Code: code, Name: name, Kind: kind, Node: node, Machine: machine,
			Remote: c.Remote, Door: c.Door, Replaces: replaces, EncPub: pub, CloseOld: func(closeAll func()) {
				closeOnce := sync.OnceFunc(closeAll)
				c.AfterReply(closeOnce)
				c.OnClose(closeOnce) // the answer could not be sent: the old token is dead either way
			}})
		if err != nil {
			if asked != "" && m.PairingOf(code) == "" && m.PairFailed != nil { // the code was spent on a refusal: nothing more comes of it
				m.PairFailed(asked, "The main computer refused "+textsafe.Clip(textsafe.Oneline(name), 60)+": "+RefusalOf(err))
			}
			return nil, err
		}
		if pairing != "" && m.PairJoined != nil {
			m.PairJoined(pairing, textsafe.Clip(textsafe.Oneline(name), 60)+" joined.")
		}
		if replaced {
			emit("device.revoked", map[string]any{"device": replaces, "person": orNil(d.Person)}, nil, "device "+replaces+" replaced by "+d.ID)
		}
		row := m.Row(d)
		row["pairing"] = pairing
		emit("device.paired", row, nil, d.Name+" paired")
		res := map[string]any{"accepted": true, "token": token, "device": d.ID, "node": orNil(d.Node)}
		if d.Node != "" && m.LoginOwnerOf != nil {
			if key, known := m.LoginOwnerOf(d.Node); known {
				res["login_owner"] = key
			}
		}
		if d.Node != "" && c.Door != rpc.RelayDoor {
			return res, nil // its runner asks for its place on the relay on each link (device.relay), so its token waits on no account server
		}
		// The device is paired whatever the account server says: one not registered now is on its next connection (device.relay).
		if r, err := m.enroll(d, pub, renewKey); err != nil && m.Log != nil {
			m.Log("devices: %s was not registered at the account server: %v", d.Name, err)
		} else if r != nil {
			res["relay"] = r
		}
		return res, nil
	}})
	s.Register("device.redeem_failed", rpc.Method{Unkept: true, Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		code, ok := p["code"].(string)
		if !ok {
			return nil, rpc.BadRequestError("code is a string", "code", rpc.InvalidParams)
		}
		reason, ok := p["reason"].(string)
		if !ok || strings.TrimSpace(reason) == "" {
			return nil, rpc.BadRequestError("reason is why the device could not join, a string", "reason", rpc.InvalidParams)
		}
		if m == nil {
			return nil, pairingRefused()
		}
		pairing, err := m.GiveUp(code, c.Remote, c.Door)
		if err != nil {
			return nil, err
		}
		if m.PairFailed != nil {
			m.PairFailed(pairing, "The device could not join: "+textsafe.Clip(textsafe.Oneline(reason), 300))
		}
		return map[string]any{"accepted": true}, nil
	}})
	s.Register("device.revoke", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		if m == nil {
			return nil, rpc.SettledGone("device", id)
		}
		d, err := m.controlled(c, id, Remove, "a member revokes only their own devices")
		if rpc.IsNotFound(err) {
			return nil, rpc.SettledGone("device", id)
		} else if err != nil {
			return nil, err
		}
		remover := PersonOf(c)
		if remover == m.whose(d) {
			remover = ""
		}
		found, err := m.revoke(d.ID, remover)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.SettledGone("device", id)
		}
		emit("device.revoked", map[string]any{"device": d.ID, "person": orNil(d.Person)}, c.Caller.ActorInfo(), "device "+d.ID+" revoked")
		return map[string]any{"accepted": true}, nil
	}})
	registerUpdate(s, m)
	registerCLIUpdate(s, m)
	registerRename(s, m, emit)
	registerRelay(s, m)
	s.Register("device.make_master", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		if m == nil || m.MakeMaster == nil {
			return nil, off()
		}
		d, err := m.controlled(c, id, MakeMain, "only the person whose device it is makes it the main computer")
		if err != nil {
			return nil, err
		}
		stop, ok := p["stop_sharing"].(bool)
		if _, has := p["stop_sharing"]; has && !ok {
			return nil, rpc.BadRequestError("stop_sharing is true or false", "stop_sharing", rpc.InvalidParams)
		}
		if stop {
			if err := m.mayStopSharingMain(c); err != nil {
				return nil, err
			}
		}
		if err := m.MakeMaster(d.ID, stop); err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true}, nil
	}})
	s.Register("device.push_token", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, _ := c.Caller.Info["device"].(string)
		if id == "" {
			return nil, rpc.Refused("device.push_token is a paired device's own call: this connection is no device", "device", "")
		}
		platform, _ := p["platform"].(string)
		if platform != "apns" {
			return nil, rpc.BadRequestError("platform is apns", "platform", rpc.InvalidParams)
		}
		token, _ := p["token"].(string)
		if token == "" || len(token) > maxPushToken {
			return nil, rpc.BadRequestError("token is the push token the OS gave, a string of at most 4096 bytes", "token", rpc.InvalidParams)
		}
		sandbox, ok := p["sandbox"].(bool)
		if _, has := p["sandbox"]; has && !ok {
			return nil, rpc.BadRequestError("sandbox is true or false", "sandbox", rpc.InvalidParams)
		}
		if m == nil {
			return nil, off()
		}
		sealPub, _ := p["seal_pub"].(string)
		if sealPub != "" {
			raw, err := base64.RawURLEncoding.DecodeString(sealPub)
			if err == nil {
				_, err = hpke.MLKEM768X25519().NewPublicKey(raw)
			}
			if err != nil {
				return nil, rpc.BadRequestError("seal_pub is the device's X-Wing public key (X25519 with ML-KEM-768), base64url", "seal_pub", rpc.InvalidParams)
			}
		}
		found, err := m.SetPush(id, Push{Platform: platform, Token: token, Sandbox: sandbox, SealPub: sealPub})
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		return map[string]any{"accepted": true}, nil
	}})
	registerNotices(s, m, emit)
	s.Register("devices.list", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		list, platforms := []map[string]any{}, []string{}
		if m != nil {
			var err error
			self, _ := c.Caller.Info["device"].(string)
			mine := "" // the owner sees everyone's, a member their own
			if c.Caller.Role != "owner" {
				mine = PersonOf(c)
			}
			asker, err := m.AskerOf(c)
			if err != nil {
				return nil, err
			}
			if list, err = m.List(self, mine, &asker); err != nil {
				return nil, err
			}
			if m.PushPlatforms != nil {
				platforms = m.PushPlatforms()
			}
		}
		out := map[string]any{"devices": list, "push_platforms": platforms}
		if m != nil && m.LastPairing != nil && c.Caller.Role == "owner" { // a pairing's text names a device: only an owner reads it
			if last := m.LastPairing(); last != nil {
				out["last_pairing"] = last
			}
		}
		return out, nil
	}})
}

// RefusalOf is a refusal's own reason as the person reads it, else what err says.
func RefusalOf(err error) string {
	var e *rpc.Error
	if errors.As(err, &e) {
		if reason, _ := e.Data["reason"].(string); reason != "" {
			return reason
		}
		return e.Message
	}
	return err.Error()
}
