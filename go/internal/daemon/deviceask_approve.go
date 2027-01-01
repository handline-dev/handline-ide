package daemon

import (
	"context"
	"slices"

	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

type eligibleAsk struct {
	grant                              accountsrv.Kept
	client                             *accountsrv.Client
	owner                              bool
	person, email                      string
	approvers                          []askApprover
	keys                               []string
	recoverDevice, recoverRegistration string
}

type askApprover struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	id   string
}

func (d *Daemon) askEligible(peer, publicKey, node string) (eligibleAsk, error) {
	grant, ok := accountsrv.Load(d.cfg.Home)
	if !ok || !grant.Owner {
		return eligibleAsk{}, askRefused()
	}
	client := accountsrv.New(grant.Server)
	registrations, err := client.Devices(grant.Key)
	if err != nil {
		return eligibleAsk{}, err
	}
	index := slices.IndexFunc(registrations, func(device accountsrv.Device) bool {
		return device.ID == peer && device.EncPub == publicKey && device.Kind == "desktop" && !device.Owner
	})
	if index < 0 {
		return eligibleAsk{}, askRefused()
	}
	owner := d.firstOwner()
	person := registrations[index].Person
	ownerMac := person == ""
	if ownerMac {
		person = owner
	}
	if !d.askPersonActive(person) {
		return eligibleAsk{}, askRefused()
	}
	approvers, err := d.askApprovers(person, owner)
	if err != nil {
		return eligibleAsk{}, err
	}
	if len(approvers) == 0 {
		return eligibleAsk{}, askRefused()
	}
	keys, err := d.masterKeys(registrations)
	if err != nil {
		return eligibleAsk{}, err
	}
	eligible := eligibleAsk{grant: grant, client: client, owner: ownerMac, person: person, email: registrations[index].Email, approvers: approvers, keys: keys}
	err = d.askRecovery(&eligible, registrations, peer, publicKey, node)
	return eligible, err
}

// askRecovery lets another approval replace an unused pairing for the exact same key and node.
// A registration that has said hello already uses its device token.
func (d *Daemon) askRecovery(eligible *eligibleAsk, registrations []accountsrv.Device, peer, publicKey, node string) error {
	paired, err := d.dev.Devices()
	if err != nil {
		return err
	}
	for _, device := range paired {
		account, err := dbpkg.AccountDevice(d.db, device.ID)
		if err != nil {
			return err
		}
		if account != peer && device.EncPub != publicKey {
			continue
		}
		bound, proved, err := d.dev.PairedPerson(device)
		if err != nil {
			return err
		}
		isOwnerRegistration := eligible.owner && slices.ContainsFunc(registrations, func(entry accountsrv.Device) bool {
			return entry.ID == account && entry.Owner && entry.EncPub == publicKey
		})
		usableRegistration := isOwnerRegistration || !eligible.owner && account == peer
		if eligible.recoverDevice != "" || device.EncPub != publicKey || device.Node != node || device.LastSeen != nil ||
			!proved || bound != eligible.person || !usableRegistration {
			return askRefused()
		}
		eligible.recoverDevice, eligible.recoverRegistration = device.ID, account
	}
	return nil
}

func (d *Daemon) askPersonActive(person string) bool {
	kind, id, valid := actor.Parse(person)
	if !valid || kind != actor.Person {
		return false
	}
	removed, err := team.Removed(d.db, id)
	return err == nil && !removed
}

func (d *Daemon) askApprovers(person, owner string) ([]askApprover, error) {
	paired, err := d.dev.Devices()
	if err != nil {
		return nil, err
	}
	var approvers []askApprover
	if person == owner {
		approvers = append(approvers, askApprover{Name: d.ownName(), Kind: machineKind()})
	}
	for _, device := range paired {
		legacyOwnerDevice := device.Person == "" && person == owner
		if device.Node == d.nodes.Self || device.Person != person && !legacyOwnerDevice {
			continue
		}
		bound, proved, err := d.dev.PairedPerson(device)
		if err != nil {
			return nil, err
		}
		if proved && (bound == person || bound == "" && person == owner) {
			approvers = append(approvers, askApprover{Name: device.Name, Kind: device.Kind, id: device.ID})
		}
	}
	return approvers, nil
}

// reachableApprovers are the approvers a new Mac's request can reach now: this machine's own app, a phone (a notice reaches it with the app
// closed) and a Mac or other device with the app connected. A device that is off, or an old install nobody opens, is left out, so the new
// Mac never names an app that cannot answer; none left means no one can approve until an app is opened.
func (d *Daemon) reachableApprovers(approvers []askApprover) []askApprover {
	reachable := []askApprover{}
	for _, approver := range approvers {
		if approver.id == "" || approver.Kind == "ios" || d.dev.Live(approver.id) {
			reachable = append(reachable, approver)
		}
	}
	return reachable
}

func (d *Daemon) askDecider(connection *rpc.Conn) string {
	person := devices.PersonOf(connection)
	if d.dev == nil || connection.DeviceRevoked() || !d.askPersonActive(person) {
		return ""
	}
	select {
	case <-connection.Done():
		return ""
	default:
	}
	if connection.Caller.Kind == "person" && connection.Remote == "" && connection.Caller.Role == "owner" && person == d.firstOwner() {
		return person
	}
	if device, _ := connection.Caller.Info["device"].(string); connection.Caller.Kind == "device" && d.dev.Live(device) {
		return person
	}
	return ""
}

func (d *Daemon) decideDeviceAsk(connection *rpc.Conn, params map[string]any) (any, error) {
	person := d.askDecider(connection)
	approve, ok := params["approve"].(bool)
	if !ok {
		return nil, rpc.BadRequestError("approve is true or false", "approve", rpc.InvalidParams)
	}
	id, _ := params["ask"].(string)
	by, device := d.askDeciderNames(connection, person)
	ask, err := d.deviceAsks.claim(person, id, approve, by, device)
	if err != nil {
		return nil, err
	}
	if approve {
		if err := d.approveDeviceAsk(connection, ask); err != nil {
			d.deviceAsks.mu.Lock()
			ask.by, ask.device = "", "" // nobody settled it: it ended on the failed approval
			d.deviceAsks.finish(ask, "ended", nil)
			d.deviceAsks.mu.Unlock()
			return nil, err
		}
	}
	return map[string]any{"accepted": true}, nil
}

// askDeciderNames are the person's name and the name of the device a decision comes from, for the row that says who settled the ask.
func (d *Daemon) askDeciderNames(connection *rpc.Conn, person string) (by, device string) {
	if kind, id, ok := actor.Parse(person); ok && kind == actor.Person {
		by, _, _ = team.Named(d.db, id)
	}
	if id, _ := connection.Caller.Info["device"].(string); id != "" && d.dev != nil {
		if paired, err := d.dev.Devices(); err == nil {
			for _, p := range paired {
				if p.ID == id {
					return by, p.Name
				}
			}
		}
		return by, ""
	}
	return by, d.ownName()
}

// claim is the open ask a decision names, taken for it. An ask already decided, ended or expired is the settled refusal, saying how it
// ended and who settled it when the row kept that; one this person never had is the generic refusal.
func (asks *deviceAsks) claim(person, id string, approve bool, by, device string) (*deviceAsk, error) {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	ask := asks.people[person]
	if ask != nil && ask.id == id && ask.state == askStateWaiting && !ask.busy && !asks.now().Before(ask.expires) {
		asks.finish(ask, "expired", nil)
		ask = nil
	}
	if ask == nil || ask.id != id || ask.state != askStateWaiting || ask.busy {
		for _, row := range asks.recent(person, asks.now()) {
			if row.ID == id {
				asked := "refused"
				if approve {
					asked = "approved"
				}
				return nil, rpc.SettledRefusal(rpc.Settled{Outcome: row.State, Same: row.State == asked,
					By: row.by, Device: row.device, At: row.At.Unix()})
			}
		}
		return nil, askRefused()
	}
	if !approve {
		ask.by, ask.device = by, device
		asks.finish(ask, "refused", nil)
	} else {
		ask.busy = true
		ask.by, ask.device = by, device
	}
	return ask, nil
}

func (d *Daemon) approveDeviceAsk(connection *rpc.Conn, ask *deviceAsk) error {
	d.joinMu.Lock()
	defer d.joinMu.Unlock()
	eligible, err := d.askEligible(ask.peer, ask.publicKey, ask.pairing.Node)
	if err != nil {
		return err
	}
	if eligible.person != ask.person || eligible.email != ask.email || eligible.grant.Server != ask.server || eligible.grant.Cluster != ask.cluster ||
		eligible.recoverDevice != ask.pairing.RecoverDevice || d.askDecider(connection) != ask.person || !d.deviceAsks.open(ask) {
		return askRefused()
	}
	relay := map[string]any{"server": ask.server, "device": ask.peer, "owner": false, "keys": eligible.keys}
	registration := ask.peer
	var ownerGrant bool
	if eligible.owner {
		const ownerMachine = true
		id, key, err := eligible.client.AddDevice(eligible.grant.Key, "desktop", ownerMachine, ask.publicKey)
		if err != nil {
			return err
		}
		registration, ownerGrant = id, true
		relay["device"], relay["key"], relay["owner"] = id, key, true
		relay["keys"] = append(eligible.keys, ask.publicKey)
	}
	err = d.pairApprovedDevice(connection, ask, eligible, registration, relay)
	if err != nil && ownerGrant {
		if cleanupErr := eligible.client.RemoveDevice(eligible.grant.Key, registration); cleanupErr != nil {
			d.cfg.Log("device approval: unused owner registration could not be removed: %v", cleanupErr)
		}
	}
	return err
}

func (asks *deviceAsks) open(ask *deviceAsk) bool {
	asks.mu.Lock()
	defer asks.mu.Unlock()
	return asks.openLocked(ask)
}

func (asks *deviceAsks) openLocked(ask *deviceAsk) bool {
	if ask.state.settled() {
		return false
	}
	if !asks.now().Before(ask.expires) {
		asks.finish(ask, "expired", nil)
		return false
	}
	select {
	case <-ask.connection.Done():
		asks.finish(ask, "ended", nil)
		return false
	default:
		return true
	}
}

func (d *Daemon) pairApprovedDevice(connection *rpc.Conn, ask *deviceAsk, eligible eligibleAsk, registration string, relay map[string]any) error {
	asks := d.deviceAsks
	asks.mu.Lock()
	defer asks.mu.Unlock()
	if current, ok := accountsrv.Load(d.cfg.Home); !ok || current != eligible.grant ||
		!asks.openLocked(ask) || d.askDecider(connection) != ask.person {
		return askRefused()
	}
	select {
	case <-d.stop:
		return context.Canceled
	default:
	}
	pairing := ask.pairing
	pairing.AccountDevice = registration
	token, device, _, err := d.dev.JoinAs(ask.person, pairing)
	if err != nil {
		return err
	}
	result := map[string]any{"accepted": true, "token": token, "device": device.ID, "node": device.Node, "relay": relay}
	if loginOwner, known := d.nodes.LoginOwnerOf(device.Node); known {
		result["login_owner"] = loginOwner
	}
	d.hub.Emit("device.paired", d.dev.Row(device), nil, device.Name+" joined")
	if registration != ask.peer {
		ask.retire = append(ask.retire, ask.peer)
	}
	if old := eligible.recoverRegistration; old != "" && old != registration && old != ask.peer {
		ask.retire = append(ask.retire, old)
	}
	asks.finish(ask, "approved", result)
	return nil
}
