package devices

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

// kinds are the Device.kind values a client may name at device.redeem.
var kinds = map[string]bool{"ios": true, "android": true, "web": true, "desktop": true, "mac": true, "server": true}

// nodeID is what a node id may be: the 16 hex digits NodeID makes, with room.
var nodeID = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// lends are the kinds that lend their machine: they redeem with its node id and are On or Off.
var lends = map[string]bool{"mac": true, "server": true}

// personOf is the person a caller is: a person's own key, or a device's person; "" for an agent or no one.
func personOf(c *rpc.Conn) string {
	switch c.Caller.Kind {
	case "person":
		return c.Caller.Key
	case "device":
		return c.Caller.Person
	}
	return ""
}

// maxPushToken bounds a push token: an APNs token is 64 hex characters and an FCM one a few hundred, so this is room, not a format.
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
		person := personOf(c)
		if v, has := p["person"]; has { // the owner makes the link of a person they invited
			k, _ := v.(string)
			if actor.KindOf(k) != actor.Person {
				return nil, rpc.BadRequestError("person is a person's key (p<n>)", "person", rpc.InvalidParams)
			}
			if k != person && c.Caller.Role != "owner" {
				return nil, rpc.Refused("a member pairs only their own devices", "person", "")
			}
			person = k
		}
		code, expires, door, pairing, ok := m.PairOn(ttl, host, person)
		if !ok && host != "" {
			return nil, rpc.Refused("no door can serve "+host+": choose one of connection.addresses", "network", "")
		} else if !ok {
			return nil, off()
		}
		return map[string]any{"accepted": true, "code": code, "pairing": pairing, "expires_at": expires.UTC().Format("2006-01-02T15:04:05Z"),
			"expires_in_s": int64(ttl / time.Second), "fingerprint": door.Fingerprint, "web_link": WebLink(door, code)}, nil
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
		if !kinds[kind] {
			kind = "" // a kind this daemon does not know is kept as none, so a newer client still pairs
		}
		node, _ := p["node"].(string)
		if lends[kind] != (node != "") || !nodeID.MatchString(node) && node != "" {
			return nil, rpc.BadRequestError("node is the machine's node id, given by a mac or a server and by nothing else", "node", rpc.InvalidParams)
		}
		machine, _ := p["machine"].(string)
		if node == "" || !nodeID.MatchString(machine) {
			machine = "" // only a machine names one; one this daemon cannot read is kept as none
		}
		replaces, _ := p["replaces"].(string)
		token, d, pairing, replaced, err := m.RedeemReplacing(Redeeming{Code: code, Name: name, Kind: kind, Node: node, Machine: machine,
			Remote: c.Remote, Door: c.Door, Replaces: replaces})
		if err != nil {
			return nil, err
		}
		if replaced {
			emit("device.revoked", map[string]any{"device": replaces}, nil, "device "+replaces+" replaced by "+d.ID)
		}
		row := m.Row(d)
		row["pairing"] = pairing
		emit("device.paired", row, nil, d.Name+" paired")
		return map[string]any{"accepted": true, "token": token, "device": d.ID, "node": orNil(d.Node)}, nil
	}})
	s.Register("device.revoke", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		if m == nil {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		if c.Caller.Role != "owner" && !m.Owns(id, personOf(c)) {
			return nil, rpc.Refused("a member revokes only their own devices", "person", "")
		}
		found, err := m.Revoke(id)
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		emit("device.revoked", map[string]any{"device": id}, c.Caller.ActorInfo(), "device "+id+" revoked")
		return map[string]any{"accepted": true}, nil
	}})
	s.Register("device.set", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		var n NodeSet
		if v, has := p["on"]; has {
			on, ok := v.(bool)
			if !ok {
				return nil, rpc.BadRequestError("on is true or false", "on", rpc.InvalidParams)
			}
			n.On = &on
		}
		if v, has := p["cpu_limit_pct"]; has {
			var pct int64 // null: no limit
			if v != nil {
				num, _ := v.(json.Number)
				var err error
				if pct, err = num.Int64(); err != nil || !slices.Contains(CPULimits, pct) {
					return nil, rpc.BadRequestError("cpu_limit_pct is 25, 50 or 75, or null for no limit", "cpu_limit_pct", rpc.InvalidParams)
				}
			}
			n.CPULimit = &pct
		}
		if n.On == nil && n.CPULimit == nil {
			return nil, rpc.BadRequestError("device.set takes on, cpu_limit_pct or both", "device", rpc.InvalidParams)
		}
		if m == nil {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		d, err := m.SetNode(id, personOf(c), n)
		if err != nil {
			return nil, err
		}
		var what []string
		if n.On != nil {
			what = append(what, map[bool]string{true: "switched On", false: "switched Off"}[*n.On])
		}
		if n.CPULimit != nil {
			what = append(what, "CPU limit changed")
		}
		emit("device.changed", m.Row(d), c.Caller.ActorInfo(), d.Name+" "+strings.Join(what, ", "))
		if n.On != nil && m.Switched != nil {
			m.Switched(d.Node)
		}
		return map[string]any{"accepted": true}, nil
	}})
	registerUpdate(s, m)
	s.Register("device.make_master", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		id, ok := p["device"].(string)
		if !ok {
			return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
		}
		if m == nil || m.MakeMaster == nil {
			return nil, off()
		}
		if !m.Owns(id, personOf(c)) {
			return nil, rpc.Refused("only the person whose device it is makes it the master", "person", "")
		}
		if err := m.MakeMaster(id); err != nil {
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
		if platform != "apns" && platform != "fcm" {
			return nil, rpc.BadRequestError("platform is apns or fcm", "platform", rpc.InvalidParams)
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
		found, err := m.SetPush(id, Push{Platform: platform, Token: token, Sandbox: sandbox})
		if err != nil {
			return nil, err
		}
		if !found {
			return nil, rpc.NotFoundError("no such device: " + id)
		}
		return map[string]any{"accepted": true}, nil
	}})
	s.Register("devices.list", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		list, platforms := []map[string]any{}, []string{}
		if m != nil {
			var err error
			self, _ := c.Caller.Info["device"].(string)
			mine := "" // the owner sees everyone's, a member their own
			if c.Caller.Role != "owner" {
				mine = personOf(c)
			}
			if list, err = m.List(self, mine); err != nil {
				return nil, err
			}
			if m.PushPlatforms != nil {
				platforms = m.PushPlatforms
			}
		}
		return map[string]any{"devices": list, "push_platforms": platforms}, nil
	}})
}
