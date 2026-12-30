package daemon

import (
	"database/sql"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
)

// A device's Share takes effect once an owner approves it (docs/design/data-policy.md): an owner's own press is its own approval, a
// member's opens an ask every owner can answer (device.share_asks, device.share_decide). Turning Share off ends the approval or
// withdraws the ask.

// ownerInApp is the owner c is in the app, "" for anyone else: an agent is none, whoever it works for. It is proved as a join's
// approver is (askDecider), since any agent can write the database.
func (d *Daemon) ownerInApp(c *rpc.Conn) string {
	if person := d.askDecider(c); person != "" && owners.Is(d.cfg.Home, person) {
		return person
	}
	return ""
}

// shareSet keeps what setting share on node as c did: off ends the record, an owner's own press approves, and any other asks the owners.
func (d *Daemon) shareSet(node string, c *rpc.Conn, share string) error {
	d.shareMu.Lock()
	defer d.shareMu.Unlock()
	kept := protected.New(d.cfg.Home)
	if share == "" || share == config.ShareOff {
		had, err := owners.EndShare(kept, node)
		if had.State == owners.ShareWaiting {
			d.withdrawShareAsk(node)
		}
		return d.shareChanged(node, err)
	}
	person, err := d.nodes.PersonOfNode(node)
	if err != nil || person == "" || owners.Approved(kept, node, person) {
		return err
	}
	r := owners.ShareRecord{Person: person, State: owners.ShareWaiting, By: person, At: time.Now().Unix()}
	if by := d.ownerInApp(c); by == person {
		r.State, r.By = owners.ShareApproved, by
	}
	was, _ := owners.ShareOf(kept, node, person)
	made, err := owners.KeepShare(kept, node, r)
	if made && r.State == owners.ShareWaiting {
		d.sendShareAsk(node)
	} else if made && was.State == owners.ShareWaiting {
		d.withdrawShareAsk(node)
	}
	return d.shareChanged(node, err)
}

// shareChanged tells the apps and the relay what a record written or ended moved; err is that write's.
func (d *Daemon) shareChanged(node string, err error) error {
	if err != nil {
		return err
	}
	if _, err := d.refreshRelayKeys(nil, keptRegistrations); err != nil {
		d.cfg.Log("relay: the main computers' keys were not refreshed: %v", err)
	}
	if dv, ok, err := d.deviceOfNode(node); err != nil {
		return err
	} else if ok {
		d.hub.Emit("device.changed", d.dev.Row(dv), nil, dv.Name+" sharing changed")
	}
	d.nodesChanged()
	return nil
}

// deviceOfNode is the paired device that lends machine node.
func (d *Daemon) deviceOfNode(node string) (devices.Device, bool, error) {
	if d.dev == nil {
		return devices.Device{}, false, nil
	}
	paired, err := d.dev.Devices()
	if err != nil {
		return devices.Device{}, false, err
	}
	i := slices.IndexFunc(paired, func(dv devices.Device) bool { return dv.Node == node })
	if i < 0 {
		return devices.Device{}, false, nil
	}
	return paired[i], true, nil
}

// shareAskOwners is every owner: an ask is theirs to read and answer.
func (d *Daemon) shareAskOwners() []string {
	roles, err := team.Roles(d.db)
	if err != nil {
		d.cfg.Log("sharing: the owners to ask were not read: %v", err)
		return nil
	}
	var out []string
	for person := range roles {
		if owners.Is(d.cfg.Home, person) {
			out = append(out, person)
		}
	}
	slices.Sort(out)
	return out
}

func shareNotice(node string) string { return "share_ask:" + node }

// sendShareAsk pushes the ask about node to every owner's phones.
func (d *Daemon) sendShareAsk(node string) {
	dv, ok, err := d.deviceOfNode(node)
	if err != nil || !ok {
		return
	}
	who := d.personName(dv.Person)
	for _, owner := range d.shareAskOwners() {
		d.hub.DeviceAskChanged(owner)
		d.push.Put(push.Note{
			Title: "Share " + dv.Name + "?", Body: who + " wants to share it with the team", ID: shareNotice(node),
			Data: map[string]string{"kind": "share_ask", "id": dv.ID}, Person: owner, KeepBadge: true,
		})
	}
}

// withdrawShareAsk takes the notice of the ask about node down from every owner's phones.
func (d *Daemon) withdrawShareAsk(node string) {
	if d.dev == nil {
		return
	}
	for _, owner := range d.shareAskOwners() {
		d.hub.DeviceAskChanged(owner)
		d.push.Put(push.Note{Withdraw: shareNotice(node), Person: owner, Silent: true, KeepBadge: true})
	}
}

// personName is the name person goes by on the board, their key when it has none.
func (d *Daemon) personName(person string) string {
	if _, id, ok := actor.Parse(person); ok {
		if name := team.PersonName(d.db, id); name != "" {
			return name
		}
	}
	return person
}

// shareAsks is device.share_asks: every ask to share a device that waits for an owner, the oldest first.
func (d *Daemon) shareAsks(*rpc.Conn, map[string]any) (any, error) {
	asks := []map[string]any{}
	if d.dev == nil {
		return map[string]any{"asks": asks}, nil
	}
	paired, err := d.dev.Devices()
	if err != nil {
		return nil, err
	}
	records := owners.Shares(protected.New(d.cfg.Home))
	for _, dv := range paired {
		r, ok := records[dv.Node]
		if dv.Node == "" || !ok || r.State != owners.ShareWaiting {
			continue
		}
		asks = append(asks, map[string]any{"device": dv.ID, "name": dv.Name, "person": r.Person, "at": time.Unix(r.At, 0).UTC().Format(time.RFC3339)})
	}
	slices.SortStableFunc(asks, func(a, b map[string]any) int { return strings.Compare(a["at"].(string), b["at"].(string)) })
	return map[string]any{"asks": asks}, nil
}

// decideShare is device.share_decide: an owner, in the app, approves or refuses an ask to share a device. A refusal puts its Share
// back to off.
func (d *Daemon) decideShare(c *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["device"].(string)
	if !ok {
		return nil, rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
	}
	approve, ok := p["approve"].(bool)
	if !ok {
		return nil, rpc.BadRequestError("approve is true or false", "approve", rpc.InvalidParams)
	}
	by := d.ownerInApp(c)
	if by == "" {
		return nil, rpc.Refused("only an owner in the app approves sharing a device", "role", "")
	}
	d.shareMu.Lock()
	defer d.shareMu.Unlock()
	paired, err := d.dev.Devices()
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(paired, func(dv devices.Device) bool { return dv.ID == id && dv.Node != "" })
	if i < 0 {
		return nil, rpc.NotFoundError("no such device to share: " + id)
	}
	node := paired[i].Node
	kept := protected.New(d.cfg.Home)
	r, ok := owners.Shares(kept)[node]
	if !ok {
		return nil, rpc.Refused("it asks for no approval: its Share is turned on there first", "share", "")
	}
	state := owners.ShareRefused
	if approve {
		state = owners.ShareApproved
	}
	if r.State != owners.ShareWaiting {
		return nil, rpc.SettledRefusal(rpc.Settled{Outcome: r.State, Same: r.State == state, By: d.personName(r.By), At: r.At})
	}
	r.State, r.By, r.At = state, by, time.Now().Unix()
	if _, err := owners.KeepShare(kept, node, r); err != nil {
		return nil, err
	}
	if !approve {
		if err := db.SetNodeShareOff(d.db, node, config.ShareOff); err != nil {
			return nil, err
		}
	}
	d.withdrawShareAsk(node)
	if err := d.shareChanged(node, nil); err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}

// shareRow is what a device's row says of its Share (share_approval): waiting, approved or refused, by whom and when; null when nothing
// was asked.
func (d *Daemon) shareRow(node string) (map[string]any, error) {
	row := map[string]any{"share_approval": nil}
	person, err := d.nodes.PersonOfNode(node)
	if err != nil || person == "" {
		return row, err
	}
	if r, ok := owners.ShareOf(protected.New(d.cfg.Home), node, person); ok {
		row["share_approval"] = map[string]any{"state": r.State, "by": r.By, "at": time.Unix(r.At, 0).UTC().Format(time.RFC3339)}
	}
	return row, nil
}

// askShares opens and pushes the asks no record holds yet. A device already shared when approvals began, or restored so by a takeover,
// is one: it is unshared until an owner answers.
func (d *Daemon) askShares() {
	asked, ended, err := keepShareAsks(d.db, d.cfg.Home, time.Now())
	if err != nil {
		d.cfg.Log("sharing: the devices to ask about were not all recorded, so one stays unshared until its Share is turned on again: %v", err)
	}
	for _, node := range asked {
		d.sendShareAsk(node)
	}
	for _, node := range ended {
		d.withdrawShareAsk(node)
	}
}

// endOffShare ends the approval or the ask of node, which shares with nobody; a refusal stays. open is whether an ask was waiting.
func endOffShare(kept owners.Kept, node string) (open bool, err error) {
	had, ok := owners.Shares(kept)[node]
	if !ok || had.State == owners.ShareRefused {
		return false, nil
	}
	_, err = owners.EndShare(kept, node)
	return err == nil && had.State == owners.ShareWaiting, err
}

// keepShareAsks holds the records to the board at the start. A device set to share that nothing was recorded for, as one already shared
// when approvals began is, gets an ask: nothing approves it by itself. A device that shares with nobody keeps no approval and no ask, as
// turning its Share off leaves it, so turning it on asks again; a refusal stays. It answers the nodes it asked for, and those whose open
// ask it ended.
func keepShareAsks(q *sql.DB, home string, now time.Time) (asked, ended []string, err error) {
	nodes, err := team.NodesByJoin(q)
	if err != nil {
		return nil, nil, err
	}
	kept := protected.New(home)
	for _, node := range nodes {
		share, id, err := db.NodeShare(q, node)
		if err != nil {
			return asked, ended, err
		}
		if !share.Valid || share.String == config.ShareOff {
			open, err := endOffShare(kept, node)
			if err != nil {
				return asked, ended, err
			}
			if open {
				ended = append(ended, node)
			}
			continue
		}
		if !id.Valid {
			continue
		}
		person := actor.Key(actor.Person, id.Int64)
		if _, ok := owners.ShareOf(kept, node, person); ok {
			continue
		}
		made, err := owners.KeepShare(kept, node, owners.ShareRecord{Person: person, State: owners.ShareWaiting, By: person, At: now.Unix()})
		if err != nil {
			return asked, ended, err
		}
		if made {
			asked = append(asked, node)
		}
	}
	return asked, ended, nil
}
