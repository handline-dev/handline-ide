package daemon

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/config"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/doorsig"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// The master moved by hand (docs/several-machines.md section 4).

// askClient is the client a master names when it asks another machine's door: not a runner's link.
const askClient = "handlined-master"

// mastership is this daemon's standing as master: its number, whether it holds its writes, and whether it must start again.
type mastership struct {
	number  atomic.Int64  // its own node row's, read at start: it changes only by a move, which starts the daemon again
	moving  atomic.Bool   // a handover runs
	writes  rpc.WriteGate // every server's writes: held while it hands over, and drained before the board is synced
	again   chan struct{}
	once    sync.Once
	checked chan struct{} // closed once the start check has run
}

func newMastership() *mastership {
	return &mastership{again: make(chan struct{}), checked: make(chan struct{})}
}

// hold refuses every write from now with why; "" takes them again.
func (m *mastership) hold(why string) {
	if why == "" {
		m.writes.Hold(nil)
	} else {
		m.writes.Hold(rpc.Refused(why, "master", ""))
	}
}

func (m *mastership) startAgain() { m.once.Do(func() { close(m.again) }) }

// StartAgain is closed once this daemon must stop and start again: as a runner once a newer master outranked it, or as master after a
// move that did not finish. Main stops it and runs its executable again.
func (d *Daemon) StartAgain() <-chan struct{} { return d.master.again }

// Checked is closed once the start check has asked the owner's other machines; main starts the tick only after it.
func (d *Daemon) Checked() <-chan struct{} { return d.master.checked }

// moves is whether this daemon takes part in moving the master: it keeps the board's copy and has a network door.
func (d *Daemon) moves() bool { return d.cfg.BoardCopy && d.cfg.Listen != "" }

// number is this master's master number.
func (d *Daemon) number() int64 { return d.master.number.Load() }

// readNumber reads the master number from the master's own node row.
func (d *Daemon) readNumber() error {
	var n int64
	if err := d.db.QueryRow("SELECT master_number FROM nodes WHERE id = ?", d.nodes.Self).Scan(&n); err != nil {
		return fmt.Errorf("read the main computer's number: %w", err)
	}
	d.master.number.Store(n)
	return nil
}

// machineKind is what a join names this machine: a mac, or a server for anything else.
func machineKind() string {
	if runtime.GOOS == "darwin" {
		return "mac"
	}
	return "server"
}

// ensureOwn keeps the master's own device in the board and its token in the protected store.
func (d *Daemon) ensureOwn() error {
	own, _ := joined.OwnOf(d.cfg.Home)
	kept := devices.Proved{Store: dbpkg.DeviceStore{DB: d.db}, Kept: protected.New(d.cfg.Home)}
	token, device, err := devices.EnsureOwn(devices.ProvedOwn{Proved: kept, Own: dbpkg.DeviceStore{DB: d.db}}, d.nodes.Self, sysres.MachineName(), machineKind(), own.Token, time.Now())
	if err != nil {
		return err
	}
	if token == own.Token && device == own.Device {
		return nil
	}
	return joined.KeepOwn(d.cfg.Home, joined.Own{Token: token, Device: device})
}

// keepOwnDoor writes the door a pairing names into the master's own node row, when it is open: where the owner's runners find it after a
// move.
func (d *Daemon) keepOwnDoor() error {
	var addr, fingerprint, signer string
	if host := d.net.defaultHost(); host != "" {
		if door, ok := d.net.door(host); ok {
			addr, fingerprint, signer = door.Addr, door.Fingerprint, door.Signer
		}
	}
	return dbpkg.SetNodeDoor(d.db, d.nodes.Self, addr, fingerprint, signer)
}

// OwnDoor is the door this machine would serve as master with cfg, without opening it: the one a pairing names by default, its
// certificate made when it has none yet. nil when no door is reachable by another machine.
func OwnDoor(cfg Config) (*runner.Door, error) {
	if cfg.Listen == "" {
		return nil, nil
	}
	if cfg.plain() {
		addr, err := plainAddr(cfg.Listen, cfg.ifaces)
		if err != nil {
			return nil, err
		}
		cfg.Listen = addr
	}
	if err := checkBind(cfg.Listen); err != nil {
		return nil, err
	}
	_, port, _ := net.SplitHostPort(cfg.Listen)
	if port == "0" { // bound only when listening: no address to give
		return nil, nil
	}
	n := &netDoors{cfg: cfg, port: port}
	if !cfg.plain() {
		n.src = &certSource{certFile: cfg.CertFile, keyFile: cfg.KeyFile}
	}
	hosts, specs, _, picked, chosen := n.wantAll(nil)
	name := n.machineDoorHost(picked, chosen, hosts)
	if name == "" {
		return nil, nil
	}
	var host netAddress
	for _, a := range hosts {
		if a.Host == name || !chosen && cfg.Advertise != "" && a.Host == n.listenHost() {
			host = a
			break
		}
	}
	if len(host.IPs) == 0 {
		return nil, nil
	}
	addr := net.JoinHostPort(name, port)
	if !chosen && cfg.Advertise != "" {
		addr = cfg.Advertise
	}
	door := &runner.Door{Addr: addr}
	if specs[host.IPs[0].String()].tls {
		src, err := n.tlsSource()
		if err != nil {
			return nil, err
		}
		c, err := src.get()
		if err != nil || len(c.Certificate) == 0 {
			return nil, fmt.Errorf("network listener certificate: %v", err)
		}
		sum := sha256.Sum256(c.Certificate[0])
		door.FP = hex.EncodeToString(sum[:])
		key, err := accountsrv.DoorSigner(cfg.Home)
		if err != nil {
			return nil, fmt.Errorf("door identity key: %w", err)
		}
		door.Signer = doorsig.Fingerprint(key.PublicKey())
	}
	return door, nil
}

// applyPromotion writes a promotion this home was made master by into the board, once: the master number it took, and the sessions
// the board has as the old master's own, which are that machine's now (taken back like any offline runner's, slice 9), while this
// machine's sessions, which it ran as a runner, are its own.
func applyPromotion(db *sql.DB, home, self string, now time.Time) error {
	p, ok := joined.PromotionOf(home)
	if !ok {
		return nil
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := dbpkg.RaiseMasterNumber(tx, self, p.Number); err != nil {
		return err
	}
	type held struct{ agent, handle string }
	var theirs, mine []held
	rs, err := tx.Query("SELECT agent, terminal FROM agent_state WHERE terminal IS NOT NULL AND terminal != ''")
	if err != nil {
		return err
	}
	for rs.Next() {
		var h held
		if err := rs.Scan(&h.agent, &h.handle); err != nil {
			rs.Close()
			return err
		}
		if node, local, ok := term.OnRunner(h.handle); !ok {
			theirs = append(theirs, h)
		} else if node == self {
			mine = append(mine, held{h.agent, local})
		}
	}
	if err := errors.Join(rs.Err(), rs.Close()); err != nil {
		return err
	}
	if p.From != "" && p.From != self {
		for _, h := range theirs {
			if err := dbpkg.SetTerminalHandle(tx, h.agent, term.RunnerHandle(p.From, h.handle)); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO node_sessions(agent, node, handle, opened_at) VALUES(?, ?, ?, ?)
				ON CONFLICT(agent) DO UPDATE SET node = excluded.node, handle = excluded.handle, session = '', opened_at = excluded.opened_at`,
				h.agent, p.From, h.handle, now.Unix()); err != nil {
				return err
			}
		}
	}
	for _, h := range mine {
		if err := dbpkg.SetTerminalHandle(tx, h.agent, h.handle); err != nil {
			return err
		}
	}
	if _, err := tx.Exec("DELETE FROM node_sessions WHERE node = ?", self); err != nil {
		return err
	}
	stopped, err := endMakeMain(tx, self, p.From, now)
	if err != nil {
		return err
	}
	if stopped != "" { // before the commit, which ends the row: a start that failed in between would not end the approval again
		if _, err := owners.EndShare(protected.New(home), stopped); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return joined.DropPromotion(home)
}

// outrankedBy asks each door at once whether a master above this one is there (MasterSays.Above), and joins the highest that is; true
// once it joins one.
func (d *Daemon) outrankedBy(doors []runner.NodeDoor) bool {
	own, ok := joined.OwnOf(d.cfg.Home)
	if !ok || len(doors) == 0 {
		return false
	}
	asks := make([]hlclient.Door, len(doors))
	for i, door := range doors {
		asks[i] = hlclient.Door{Node: door.Node, Addr: door.Addr, FP: door.FP, Signer: door.Signer}
	}
	best, says, found := hlclient.Highest(asks, own.Token, askClient)
	mine := d.number()
	if !found || !says.Above(mine, d.nodes.Self) {
		return false
	}
	select {
	case <-d.stop: // asked while this daemon stopped
		return false
	default:
	}
	if !d.master.moving.CompareAndSwap(false, true) { // a handover joins the next master by itself
		return false
	}
	d.cfg.Log("master: %s is the main computer, number %d, above this one's %d: this machine joins it as a runner", best.Node, says.Number, mine)
	d.becomeRunner(joined.Master{Addrs: []string{best.Addr}, Fingerprint: best.FP, Signer: best.Signer, Token: own.Token, Device: own.Device,
		At: time.Now().Unix(), Node: best.Node, Number: says.Number})
	return true
}

// becomeRunner holds the writes, keeps m as the master this home joined with its own device's token and the owner machines' keys, and
// has main stop the tick and start it again: as a runner, which sets this board aside unchanged.
func (d *Daemon) becomeRunner(m joined.Master) {
	d.master.hold(d.ownName() + " is no longer the main computer: it joins the main computer at " + m.First())
	m.Keys = d.relayKeys()
	if err := joined.KeepSetAside(d.cfg.Home, joined.SetAside{Since: time.Now().Unix(), Master: m.Number}); err != nil {
		d.cfg.Log("master: the set-aside board was not noted: %v", err)
	}
	if err := joined.Become(d.cfg.Home, m); err != nil { // started again as master, its start check tries again
		d.cfg.Log("master: the main computer to join was not kept: %v", err)
	}
	d.master.startAgain()
}

// stopWork stops the tick (Config.StopWork) and waits for it.
func (d *Daemon) stopWork() {
	if d.cfg.StopWork != nil {
		d.cfg.StopWork()
	}
}

// canHandOver is why this master cannot hand over to node now, nil when it can; it answers its own device and node's door.
func (d *Daemon) canHandOver(node string) (own joined.Own, addr, fp, signer string, err error) {
	if d.copier == nil || d.nodes.Copy == nil || !d.moves() {
		return own, "", "", "", rpc.Refused("this main computer keeps no copy of its board now", "copy", "")
	}
	if holds, err := d.nodes.Holds(node); err != nil {
		return own, "", "", "", err
	} else if !holds {
		return own, "", "", "", rpc.Refused("only a shared device can be the main computer: turn on Share on it first", "share", "")
	}
	if d.nodes.CopyOf(node) == nil {
		return own, "", "", "", rpc.Refused("that machine does not hold the board's copy yet", "copy", "")
	}
	if opens, heard, err := d.nodes.OpensBoard(node); err != nil {
		return own, "", "", "", err
	} else if !heard {
		return own, "", "", "", rpc.Refused("that machine has not reported since it connected: try again in a moment", "node", "")
	} else if !opens {
		return own, "", "", "", rpc.Refused("that machine's Handline cannot open this board: update it first", "version", "")
	}
	own, ok := joined.OwnOf(d.cfg.Home)
	if !ok {
		return own, "", "", "", rpc.Refused("this main computer has no device of its own to join the next one with", "device", "")
	}
	var a, f, g sql.NullString
	if err := d.db.QueryRowContext(context.Background(), "SELECT door, door_fp, door_signer FROM nodes WHERE id = ?", node).Scan(&a, &f, &g); err != nil {
		return own, "", "", "", fmt.Errorf("the door of node %s: %w", node, err)
	}
	if a.String == "" {
		return own, "", "", "", rpc.Refused("that machine has no network door to serve as the main computer", "door", "")
	}
	if f.String != "" && g.String == "" {
		return own, "", "", "", rpc.Refused("that machine's Handline is older than the door identity key: update it first", "door", "")
	}
	return own, a.String, f.String, g.String, nil
}

// handover is node.handover: this master holds its writes, stops its work, syncs its last change into the copy and waits until the
// calling runner holds it; it answers the number the runner takes, and once the answer is sent joins it as a runner.
func (d *Daemon) handover(c *rpc.Conn, _ map[string]any) (any, error) {
	node := d.nodes.NodeOf(c.Root())
	if node == "" {
		return nil, rpc.Refused("node.handover is a runner's own call, on its link", "node", "")
	}
	if c.Door == rpc.RelayDoor { // the board's copy is not sent over the relay, so its last changes would never arrive
		return nil, rpc.Refused("the main computer hands over only on a direct link: the board's copy is not sent over the relay", "relay", "")
	}
	own, addr, fp, signer, err := d.canHandOver(node)
	if err != nil {
		return nil, err
	}
	if !d.master.moving.CompareAndSwap(false, true) {
		return nil, rpc.Refused("the main computer is already moving to another machine", "master", "")
	}
	number := d.number() + 1
	ctx, cancel := context.WithTimeout(context.Background(), runner.HandoverWait)
	defer cancel()
	go func() { // the runner hanging up ends the wait
		select {
		case <-c.Done():
			cancel()
		case <-ctx.Done():
		}
	}()
	d.master.hold("the main computer is moving to another machine")
	// A write let in before the hold commits before the board is synced, so none is answered here and missing there.
	err = d.master.writes.Drain(ctx)
	if err != nil {
		err = fmt.Errorf("the writes under way did not finish in time: %w", err)
	}
	d.stopWork()
	var txid uint64
	if err == nil {
		txid, err = d.copier.Synced(ctx)
	}
	if err == nil && !d.nodes.Copy.WaitHolds(node, txid, ctx.Done()) {
		err = errors.New("that machine did not take the board's last changes in time")
	}
	if err != nil {
		d.cfg.Log("master: the move to %s did not finish, so this main computer starts again: %v", node, err)
		d.master.startAgain() // the work stopped does not resume in place
		return nil, rpc.Refused("the main computer did not hand over: "+err.Error(), "copy", "")
	}
	m := joined.Master{Addrs: []string{addr}, Fingerprint: fp, Signer: signer, Token: own.Token, Device: own.Device, At: time.Now().Unix(), Node: node,
		Number: number}
	c.AfterReply(func() { d.becomeRunner(m) })
	// The runner is gone and may or may not have taken over, as when this machine slept through its wait: the start check finds out.
	c.IfUnsent(d.master.startAgain)
	d.cfg.Log("master: handing over to %s as the main computer, number %d", node, number)
	return map[string]any{"number": number}, nil
}

// endMakeMain ends the make-main action the old master (from) began, which this board's copy carries as running: this machine is the main
// computer now. One that was to stop the old one sharing does so here, so nothing is written off unless the move happened; stopped is
// that machine, "" for none.
func endMakeMain(q dbpkg.Q, self, from string, now time.Time) (stopped string, err error) {
	rows, err := actions.Of(q, actions.KindMakeMain, actions.Running)
	if err != nil {
		return "", err
	}
	name, err := dbpkg.NodeName(q, self, sysres.MachineName())
	if err != nil || name == "" {
		name = "The new main computer"
	}
	for _, row := range rows {
		if was, _ := row.Facts["from"].(string); from != "" && was != "" && was != from { // another handover's, left running on a board
			continue
		}
		// Only the move that put this machine there: a failed move's row to another one can still be running on the board.
		if stop, _ := row.Facts["stop_sharing"].(bool); stop && from != "" && row.Subject == self {
			if err := dbpkg.SetNodeShareOff(q, from, config.ShareOff); err != nil {
				return "", err
			}
			stopped = from
		}
		if _, err := actions.End(q, row.ID, actions.Done, name+" is the main computer now.", now.Unix()); err != nil {
			return "", err
		}
	}
	return stopped, nil
}
