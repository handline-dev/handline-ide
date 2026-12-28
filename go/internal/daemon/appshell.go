package daemon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"reflect"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// appShell is the Mac app around this daemon, as its shell tells it (app.state) on its own connection: the version it runs, the newer
// one its update channel has, that channel and its build's own, and that connection, on which the daemon asks it to install that one
// (app.update) or to use another channel (app.set_channel).
type appShell struct {
	mu           sync.Mutex
	conn         *rpc.Conn
	version      string
	ready        string
	channel      string
	own          string
	updating     *runner.AppUpdating               // its update in progress, nil when none runs
	wait         time.Duration                     // how long app.update may take to answer; 0 is appUpdateWait
	machine      func() string                     // the name of the machine it runs on, which its refusals say; nil is the name the computer gives itself
	readyChanged func()                            // called when the version it has ready or its update in progress changes, as node.status reads them; nil for none
	appReported  func(string, *runner.AppUpdating) // called for each app.state with mu held
}

// where is the name of the app's machine: a refusal reaches the app on any machine of the cluster, so it names the one meant.
func (a *appShell) where() string {
	if a.machine != nil {
		if name := a.machine(); name != "" {
			return name
		}
	}
	return sysres.MachineName()
}

// appUpdateWait bounds the shell's answer to app.update, which it gives before it starts again.
const appUpdateWait = 30 * time.Second

// register adds app.state: only the founder's app on this machine's socket tells it.
func (a *appShell) register(s *rpc.Server) {
	s.Register("app.state", rpc.Method{Handler: func(c *rpc.Conn, p map[string]any) (any, error) {
		if c.Remote != "" || c.Caller.Kind != "person" || c.HelloClient() != "electron" {
			return nil, rpc.Refused("app.state is the Mac app's own call, on "+a.where()+"'s socket", "app", "")
		}
		version, _ := p["version"].(string)
		if version == "" {
			return nil, rpc.BadRequestError("version is the app's version", "version", rpc.InvalidParams)
		}
		ready, _ := p["ready"].(string)
		channel, _ := p["channel"].(string)
		own, _ := p["own"].(string)
		var update *runner.AppUpdating
		if v, given := p["update"]; given && v != nil {
			var ok bool
			if update, ok = runner.UpdatingOf(v); !ok {
				return nil, rpc.BadRequestError("update is {phase: preparing, downloading or installing, fraction: 0 to 1}", "update", rpc.InvalidParams)
			}
		}
		root := c.Root()
		a.mu.Lock()
		first, moved, notify := a.conn != root, a.ready != ready || !reflect.DeepEqual(a.updating, update), a.readyChanged
		a.conn, a.version, a.ready, a.channel, a.own, a.updating = root, version, ready, channel, own, update
		if a.appReported != nil {
			a.appReported(version, update)
		}
		a.mu.Unlock()
		if moved && notify != nil {
			notify()
		}
		if first {
			root.OnClose(func() { // an app gone has nothing to install
				a.mu.Lock()
				gone := a.conn == root
				moved, notify := gone && (a.ready != "" || a.updating != nil), a.readyChanged
				if gone {
					a.conn, a.ready, a.channel, a.own, a.updating = nil, "", "", "", nil
				}
				a.mu.Unlock()
				if moved && notify != nil {
					notify()
				}
			})
		}
		return map[string]any{}, nil
	}})
}

// readyVersion is the version the app's channel has for it to install, "" for none or no app: the master's own Update.
func (a *appShell) readyVersion() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.ready
}

// beat is the app as the master's own heartbeat says it, nil when none is open.
func (a *appShell) beat() *runner.App {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.conn == nil {
		return nil
	}
	return &runner.App{Version: a.version, Ready: a.ready, Channel: a.channel, Own: a.own, Update: a.updating}
}

// macApp is the channel the app uses and its build's own; false when no app is open.
func (a *appShell) macApp() (settingsreg.MacApp, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return settingsreg.MacApp{Channel: a.channel, Own: a.own}, a.conn != nil
}

// setChannel asks the app to use the update channel pick ("" for its build's own) and returns once it saved it.
func (a *appShell) setChannel(pick string) error {
	a.mu.Lock()
	conn, channel, own, wait := a.conn, a.channel, a.own, a.wait
	a.mu.Unlock()
	switch {
	case conn == nil:
		return rpc.Refused("the Mac app is not open on "+a.where(), "app", "")
	case channel == "":
		return rpc.Refused("the Mac app on "+a.where()+" reads no updates (a build from a checkout)", "app", "")
	}
	if wait <= 0 {
		wait = appUpdateWait
	}
	var arg any
	if pick != "" {
		arg = pick
	}
	got, err := conn.Call("app.set_channel", map[string]any{"channel": arg}, wait)
	if err != nil {
		if re, ok := errors.AsType[*rpc.Error](err); ok {
			err = errors.New(re.Message)
		}
		return rpc.Refused("the Mac app did not take the channel: "+err.Error(), "app", "")
	}
	want := pick
	if want == "" {
		want = own
	}
	if now, _ := got["channel"].(string); now != want {
		return rpc.Refused(fmt.Sprintf("the Mac app reads %q, not %s", now, want), "app", "")
	}
	a.mu.Lock()
	if a.conn == conn {
		a.channel = want
	}
	a.mu.Unlock()
	return nil
}

// update asks the app to install to, the cluster's newest release, and returns its answer, which it gives before it starts again.
func (a *appShell) update(to string) error {
	return a.ask(to, installNow)
}

// installIdle asks the app to install to only while no window of it is open, and returns its answer.
func (a *appShell) installIdle(to string) error {
	return a.ask(to, installIdle)
}

// installWhen is when app.update installs: at once, or only while no window of the app is open.
type installWhen bool

const (
	installNow  installWhen = false
	installIdle installWhen = true
)

func (a *appShell) ask(to string, when installWhen) error {
	a.mu.Lock()
	conn := a.conn
	a.mu.Unlock()
	switch {
	case conn == nil:
		return rpc.Refused("the Mac app is not open on "+a.where(), "app", "")
	case to == "":
		return rpc.Refused("it runs the newest version", "build", "")
	}
	return a.install(conn, to, when)
}

// install is app.update of version on conn, with the app's answer as a refusal when it gave none.
func (a *appShell) install(conn *rpc.Conn, version string, when installWhen) error {
	a.mu.Lock()
	wait := a.wait
	a.mu.Unlock()
	if wait <= 0 {
		wait = appUpdateWait
	}
	p := map[string]any{"version": version}
	if when == installIdle {
		p["idle"] = true
	}
	if _, err := conn.Call("app.update", p, wait); err != nil {
		if re, ok := errors.AsType[*rpc.Error](err); ok {
			err = errors.New(re.Message)
		}
		return rpc.Refused("the Mac app did not install "+version+": "+err.Error(), "app", "")
	}
	return nil
}

// ownName is the one name of this daemon's machine, its device's: a refusal names it, since its reader may sit at another machine.
func (d *Daemon) ownName() string { return sysres.OwnName(d.db, d.cfg.Home) }

// updateDevice is device.update: the master's own machine through its Mac app, a lent one through its heartbeat.
func (d *Daemon) updateDevice(device string) error {
	var node string
	err := d.db.QueryRowContext(context.Background(), "SELECT id FROM nodes WHERE device = ?", device).Scan(&node)
	if errors.Is(err, sql.ErrNoRows) {
		return rpc.Refused("only a Mac or a server that joined takes the main computer's build", "kind", "")
	} else if err != nil {
		return err
	}
	daemon, app := d.versionsOn(node)
	hold := d.updates.begin(node, daemon, app, time.Now())
	d.nodesChanged()
	if node == d.nodes.Self {
		err = d.app.update(d.newestVersion())
	} else {
		err = d.nodes.UpdateNode(node)
	}
	answer := updateRefused
	if err == nil {
		answer = updateAccepted
	}
	d.updates.end(node, hold, answer)
	if err == nil {
		d.beginUpdateAction(node, daemon, app)
	}
	d.nodesChanged()
	if err == nil { // a hold that runs out says so, as nothing else may tell the master's own row
		time.AfterFunc(updateHoldFor, func() {
			select {
			case <-d.stop:
			default:
				d.nodesChanged()
			}
		})
	}
	return err
}

// versionsOn is the daemon and Mac app versions node was last heard on, "" for one not heard.
func (d *Daemon) versionsOn(node string) (daemon, app string) {
	b, _, ok := d.nodes.Heard(node)
	if !ok {
		return "", ""
	}
	if b.App != nil {
		app = b.App.Version
	}
	return b.Version, app
}

// macApp is node's Mac app as it reported itself, false for none open: only the master's own machine picks a channel, as every
// other Mac's app runs the master's release.
func (d *Daemon) macApp(node string) (settingsreg.MacApp, bool) {
	if node != d.nodes.Self {
		return settingsreg.MacApp{}, false
	}
	return d.app.macApp()
}

// setAppChannel is setting.set of a device's update_channel: the master's own machine's, through its Mac app.
func (d *Daemon) setAppChannel(node, pick string) error {
	if node != d.nodes.Self {
		return rpc.Refused("only the main computer's Mac app picks a channel, the others run its version", "app", "")
	}
	return d.app.setChannel(pick)
}

// setNode is setting.set of a machine's on, cpu_limit_pct, share or share_with, on the device that shares it.
func (d *Daemon) setNode(node string, c *rpc.Conn, set devices.NodeSet) error {
	if d.dev == nil {
		return rpc.NotFoundError("no device lends machine " + node)
	}
	asker, err := d.dev.AskerOf(c)
	if err != nil {
		return err
	}
	return d.dev.SetMachine(node, asker, set, c.Caller.ActorInfo(), d.hub.Emit)
}

// worksFor is the person agent works for, its owner (the first owner's when it names none), and whether they are an owner.
func (d *Daemon) worksFor(agent string) (string, bool, error) {
	person, err := addr.OwnerOf(d.db, agent)
	if err != nil {
		return "", false, err
	}
	return person, owners.Is(d.cfg.Home, person), nil
}

// firstOwner is the founder key's person, whose a device paired before people had keys is.
func (d *Daemon) firstOwner() string { return founderOf(d.cfg.Home) }

// founderOf is the person the founder key of home acts as: the one kept beside it, else the first person.
func founderOf(home string) string {
	if who, ok := owners.Founder(protected.New(home)); ok {
		return who
	}
	return actor.OwnerKey
}
