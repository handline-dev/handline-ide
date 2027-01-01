package daemon

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

func (d *Daemon) registerDeviceAsks(server *rpc.Server) {
	server.Register("device.ask", rpc.Method{Unkept: true, OwnEvent: true, Handler: d.deviceAsk})
	server.Register("device.ask_reveal", rpc.Method{Unkept: true, OwnEvent: true, Handler: d.revealDeviceAsk})
	server.Register("device.ask_wait", rpc.Method{Waits: true, Handler: d.waitDeviceAsk})
	server.Register("device.asks", rpc.Method{Read: true, Handler: d.listDeviceAsks})
	server.Register("device.ask_decide", rpc.Method{Unkept: true, OwnEvent: true, Handler: d.decideDeviceAsk})
}

func askBytes(params map[string]any, field string) ([32]byte, error) {
	var value [32]byte
	wire, _ := params[field].(string)
	if len(wire) == base64.RawURLEncoding.EncodedLen(len(value)) {
		if count, err := base64.RawURLEncoding.Strict().Decode(value[:], []byte(wire)); err == nil && count == len(value) {
			return value, nil
		}
	}
	return value, rpc.BadRequestError(field+" is 32 bytes in unpadded base64url", field, rpc.InvalidParams)
}

func (d *Daemon) deviceAsk(connection *rpc.Conn, params map[string]any) (any, error) {
	peer, relayPeer := strings.CutPrefix(connection.Remote, "relay:")
	if connection.Door != rpc.RelayDoor || !relayPeer || peer == "" || connection.Caller.Kind != "anonymous" || d.dev == nil {
		return nil, askRefused()
	}
	newKey, err := askBytes(map[string]any{"enc_pub": connection.PeerKey}, "enc_pub")
	if err != nil {
		return nil, askRefused()
	}
	commitment, err := askBytes(params, "commitment")
	if err != nil {
		return nil, err
	}
	name, _ := params["name"].(string)
	name = strings.TrimSpace(name)
	if name == "" || len(name) > 256 || strings.ContainsAny(name, "\r\n\t") {
		return nil, rpc.BadRequestError("name is how the new Mac is listed", "name", rpc.InvalidParams)
	}
	node, _ := params["node"].(string)
	machine, _ := params["machine"].(string)
	kind, machine, err := devices.JoinShape("mac", node, machine)
	if err != nil {
		return nil, err
	}
	eligible, err := d.askEligible(peer, connection.PeerKey, node)
	if err != nil {
		return nil, err
	}
	key, err := accountsrv.StaticKey(d.cfg.Home)
	if err != nil {
		return nil, err
	}
	ask := &deviceAsk{
		person: eligible.person, email: eligible.email, peer: peer, publicKey: connection.PeerKey, connection: connection,
		server: eligible.grant.Server, cluster: eligible.grant.Cluster, commitment: commitment,
		mainKey: [32]byte(key.Public), newKey: newKey,
		pairing: devices.Redeeming{Name: name, Kind: kind, Node: node, Machine: machine, Remote: connection.Remote,
			EncPub: connection.PeerKey, RecoverDevice: eligible.recoverDevice},
	}
	eligible.approvers = d.reachableApprovers(eligible.approvers)
	for _, approver := range eligible.approvers {
		if approver.Kind == "ios" && approver.id != "" {
			ask.phones = append(ask.phones, approver.id)
		}
	}
	_, _ = rand.Read(ask.challenge[:])
	if err := d.deviceAsks.start(ask); err != nil {
		return nil, err
	}
	connection.ExtendRelayRead(ask.expires.Add(time.Second))
	connection.OnClose(func() {
		if retire := d.deviceAsks.disconnect(ask); len(retire) > 0 {
			if grant, ok := accountsrv.Load(d.cfg.Home); ok && grant.Owner && grant.Server == ask.server && grant.Cluster == ask.cluster {
				for _, id := range retire {
					d.removeRelayRegistration(id, ask.pairing.Name)
				}
			}
		}
	})
	return map[string]any{
		"ask": ask.id, "challenge": base64.RawURLEncoding.EncodeToString(ask.challenge[:]),
		"expires_at": ask.expires.UTC().Format(time.RFC3339), "approvers": eligible.approvers,
	}, nil
}

// onConnection runs under deviceAsks.mu. The connection's identity binds every stage to the relay session that started it.
func (asks *deviceAsks) onConnection(connection *rpc.Conn, params map[string]any) *deviceAsk {
	id, _ := params["ask"].(string)
	ask := asks.connections[connection.Root()]
	if connection.Caller.Kind != "anonymous" || ask == nil || ask.id != id {
		return nil
	}
	return ask
}

func (d *Daemon) revealDeviceAsk(connection *rpc.Conn, params map[string]any) (any, error) {
	nonce, nonceErr := askBytes(params, "nonce")
	challenge, challengeErr := askBytes(params, "challenge")
	asks := d.deviceAsks
	asks.mu.Lock()
	defer asks.mu.Unlock()
	ask := asks.onConnection(connection, params)
	if ask == nil || ask.state != askStateAsking {
		return nil, askRefused()
	}
	if !asks.now().Before(ask.expires) {
		asks.finish(ask, "expired", nil)
		return nil, askRefused()
	}
	if nonceErr != nil || challengeErr != nil || ask.challenge != challenge || sha256.Sum256(nonce[:]) != ask.commitment {
		asks.finish(ask, "ended", nil)
		return nil, askRefused()
	}
	ask.code = devices.ApprovalCode(ask.mainKey, ask.newKey, nonce, challenge)
	ask.state = askStateWaiting
	asks.save(ask.person, deviceAskRow{ID: ask.id, Name: ask.pairing.Name, Email: ask.email, State: "waiting", At: ask.expires.UTC()})
	if len(ask.phones) != 0 {
		ask.delivery = push.NewDelivery(ask.phones)
		asks.notify(push.Note{
			Title: "Is this your new Mac?", Body: ask.pairing.Name + ", signed in as " + ask.email,
			ID: ask.noticeID(), Data: map[string]string{"kind": "device_ask", "id": ask.id},
			Person: ask.person, KeepBadge: true, Delivery: ask.delivery,
		})
	}
	asks.changed(ask.person)
	return map[string]any{"accepted": true}, nil
}

func (d *Daemon) waitDeviceAsk(connection *rpc.Conn, params map[string]any) (any, error) {
	asks := d.deviceAsks
	asks.mu.Lock()
	ask := asks.onConnection(connection, params)
	if ask == nil || ask.waiting || ask.state == askStateAsking {
		asks.mu.Unlock()
		return nil, askRefused()
	}
	ask.waiting = true
	asks.mu.Unlock()
	select {
	case <-ask.done:
		return ask.result, nil
	case <-connection.Done():
		return nil, rpc.ErrHungUp
	case <-d.stop:
		return map[string]any{"state": "ended"}, nil
	}
}

func (d *Daemon) listDeviceAsks(connection *rpc.Conn, _ map[string]any) (any, error) {
	person := d.askDecider(connection)
	if person == "" {
		return nil, askRefused()
	}
	return map[string]any{"asks": d.deviceAsks.rows(person)}, nil
}
