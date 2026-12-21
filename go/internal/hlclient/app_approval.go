package hlclient

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/devices"
)

type AppApproval struct {
	Code      string        `json:"code"`
	ExpiresAt time.Time     `json:"expiresAt"`
	Approvers []AppApprover `json:"approvers"`
}

type AppApprover struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type AppApprovalEnded string

func (state AppApprovalEnded) Error() string { return "device approval " + string(state) }

const ownerApproval, memberApproval = true, false

type approvalRefusal struct{ method, gate string }

func (err *approvalRefusal) Error() string {
	return fmt.Sprintf("device approval %s refused (%s)", err.method, err.gate)
}

// The main can retire an owner's provisional registration after a reply is lost.
func retryAppRegistration(err error, owner bool) bool {
	if accountsrv.Is(err, "unauthorized") {
		return true
	}
	var refused *approvalRefusal
	return owner && errors.As(err, &refused) && refused.method == "device.ask" && refused.gate == "device_ask"
}

type approvalGrant struct {
	Token, Device, Node string
	LoginOwner          string `json:"login_owner"`
	Relay               struct {
		Server, Device, Key string
		Owner               bool
		Keys                []string
	}
}

func approveOwnerAppTeam(ctx context.Context, home string, kept accountsrv.Kept, device Joining, show func(AppApproval) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	client := accountsrv.New(kept.Server)
	registered, err := client.Devices(kept.Key)
	if err != nil {
		return err
	}
	var keys [][]byte
	for _, entry := range registered {
		if key, err := relay.DecodeKey(entry.EncPub); entry.Owner && err == nil {
			keys = append(keys, key)
		}
	}
	static, err := accountsrv.StaticKey(home)
	if err != nil {
		return err
	}
	tokens := &accountsrv.Tokens{C: client, Key: kept.Key}
	dialer := &relay.Dialer{Base: kept.Server, Token: tokens.Get, Key: static, Keys: func() [][]byte { return keys }}
	defer dialer.Close()
	stop := context.AfterFunc(ctx, dialer.Close)
	defer stop()
	conn, err := dialOver(dialer, "/rpc", nil)
	if err != nil {
		return errors.Join(ErrMainOffline, err)
	}
	defer conn.Close()
	return keepApprovalFromRelay(conn, static, home, kept, device, ownerApproval, show)
}

func keepApprovalFromRelay(conn *websocket.Conn, static relay.Keypair, home string, kept accountsrv.Kept, device Joining, owner bool, show func(AppApproval) error) error {
	peer, ok := conn.UnderlyingConn().(interface{ PeerKey() []byte })
	if !ok || len(peer.PeerKey()) != 32 || len(static.Public) != 32 {
		return errors.New("approval needs the proved relay keys")
	}
	grant, err := askForAppApproval(conn, [32]byte(peer.PeerKey()), [32]byte(static.Public), device, show)
	if err != nil {
		return err
	}
	return keepAppApproval(home, kept, device, owner, grant)
}

func askForAppApproval(conn *websocket.Conn, mainKey, newKey [32]byte, device Joining, show func(AppApproval) error) (approvalGrant, error) {
	var nonce [32]byte
	_, _ = rand.Read(nonce[:])
	commitment := sha256.Sum256(nonce[:])
	var ask struct {
		Ask, Challenge string
		ExpiresAt      time.Time `json:"expires_at"`
		Approvers      []AppApprover
	}
	err := approvalCall(conn, 1, "device.ask", map[string]any{
		"name": device.DeviceName, "node": device.Node, "machine": device.Machine,
		"commitment": base64.RawURLEncoding.EncodeToString(commitment[:]), "request_id": rand.Text(),
	}, time.Now().Add(RelayWait), &ask)
	if err != nil {
		return approvalGrant{}, err
	}
	challenge, err := relay.DecodeKey(ask.Challenge)
	if err != nil || ask.Ask == "" || ask.ExpiresAt.IsZero() || len(ask.Approvers) == 0 {
		return approvalGrant{}, errors.New("incomplete device approval")
	}
	var reveal struct{ Accepted bool }
	err = approvalCall(conn, 2, "device.ask_reveal", map[string]any{"ask": ask.Ask, "challenge": ask.Challenge,
		"nonce": base64.RawURLEncoding.EncodeToString(nonce[:]), "request_id": rand.Text()}, time.Now().Add(RelayWait), &reveal)
	if err != nil {
		return approvalGrant{}, err
	}
	if !reveal.Accepted {
		return approvalGrant{}, errors.New("device approval reveal was not accepted")
	}
	if err := show(AppApproval{Code: devices.ApprovalCode(mainKey, newKey, nonce, [32]byte(challenge)),
		ExpiresAt: ask.ExpiresAt, Approvers: ask.Approvers}); err != nil {
		return approvalGrant{}, err
	}
	var result struct {
		State string
		Grant approvalGrant
	}
	if err := approvalCall(conn, 3, "device.ask_wait", map[string]any{"ask": ask.Ask}, ask.ExpiresAt.Add(RelayWait), &result); err != nil {
		return approvalGrant{}, err
	}
	switch result.State {
	case "approved":
		return result.Grant, nil
	case "expired", "refused", "ended":
		return approvalGrant{}, AppApprovalEnded(result.State)
	default:
		return approvalGrant{}, errors.New("unknown device approval result")
	}
}

func approvalCall[T any](conn *websocket.Conn, id int, method string, params map[string]any, by time.Time, result *T) error {
	_ = conn.SetWriteDeadline(time.Now().Add(RelayWait))
	if err := conn.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params}); err != nil {
		return errors.Join(ErrMainOffline, err)
	}
	_ = conn.SetReadDeadline(by)
	reply := struct {
		ID     int
		Result *T
		Error  *struct{ Data struct{ Gate string } }
	}{}
	if err := conn.ReadJSON(&reply); err != nil {
		return errors.Join(ErrMainOffline, err)
	}
	if reply.Error != nil {
		return &approvalRefusal{method, reply.Error.Data.Gate}
	}
	if reply.ID != id || reply.Result == nil {
		return errors.New("incomplete device approval reply")
	}
	*result = *reply.Result
	return nil
}

func keepAppApproval(home string, kept accountsrv.Kept, device Joining, owner bool, grant approvalGrant) error {
	if grant.Token == "" || grant.Device == "" || grant.Node != device.Node || len(decodeKeys(grant.Relay.Keys)) == 0 ||
		grant.Relay.Server != kept.Server || grant.Relay.Owner != owner ||
		owner && (grant.Relay.Device == "" || grant.Relay.Key == "") ||
		!owner && grant.Relay.Device != kept.Device {
		return errors.New("incomplete device approval grant")
	}
	if owner {
		kept.Key, kept.Device, kept.Owner = grant.Relay.Key, grant.Relay.Device, true
		kept.AppDeviceID = grant.Device
	}
	if err := accountsrv.KeepLoginOwner(home, grant.LoginOwner); err != nil {
		return err
	}
	if _, ok := joined.BoardOf(home); !ok {
		if err := joined.KeepBoard(home, joined.OwnBoard); err != nil {
			return err
		}
	}
	if err := accountsrv.Save(home, kept); err != nil {
		return err
	}
	return joined.Keep(home, joined.Master{Token: grant.Token, Device: grant.Device, Keys: grant.Relay.Keys, At: time.Now().Unix()})
}
