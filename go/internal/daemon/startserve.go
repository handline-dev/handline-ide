package daemon

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"time"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/agenthost"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/chatrelay"
	"github.com/handline/handline/go/internal/chatterm"
	"github.com/handline/handline/go/internal/inputhold"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/presence"
	"github.com/handline/handline/go/internal/prompts"
	"github.com/handline/handline/go/internal/push"
	"github.com/handline/handline/go/internal/reads"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/internal/traffic"
	"github.com/handline/handline/go/internal/watcher"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/devices"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/agentload"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// wirePrompts makes the web logins and the prompt code a Chat agent's asks go through.
func (d *Daemon) wirePrompts() {
	cfg, db := d.cfg, d.db
	d.logins = newLogins(cfg)
	d.githubCheckWake = make(chan struct{}, 1)
	d.ghLogins = &ghlogin.Manager{Home: cfg.Home, Log: cfg.Log,
		Changed: func(person string) {
			d.endGitHubAction(person)
			d.reportOwnGitHub()
			d.githubChanged()
			d.wakeGitHubCheck()
		},
		CheckChanged: func(string) { d.reportOwnGitHub() }}
	d.prompts = prompts.New(db, cfg.Home)
	d.prompts.Changed = cfg.PromptChanged
	d.prompts.Started, d.prompts.Stopping = d.started, d.stop
	d.prompts.Chat = func(agent string) bool {
		if cfg.ChatPort == nil {
			return false
		}
		p := cfg.ChatPort()
		return p != nil && p.Structured(agent)
	}
	d.prompts.Emit = func(topic, typ string, data map[string]any) error {
		_, err := d.hub.Append(stream.Entry{Topic: topic, Type: typ, Data: data})
		return err
	}
	if cfg.OnPrompts != nil {
		cfg.OnPrompts(d.prompts)
	}
}

// promptSweepLoop closes, until the daemon closes, the asks' rows that no call took back after a restart or a Chat reader's return.
func (d *Daemon) promptSweepLoop() {
	defer d.wg.Done()
	t := time.NewTicker(prompts.StaleS * time.Second / 3)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
			if err := d.prompts.SweepOrphans(); err != nil {
				d.cfg.Log("  prompts: closing the asks nobody took back: %v", err)
			}
		}
	}
}

// wireTerminals makes the terminal channel, the input holds, the web tabs and the screen sources.
func (d *Daemon) wireTerminals() {
	cfg := d.cfg
	runners := d.nodes.Terminals()
	d.tchan = termchan.New(d.db, cfg.Home, func() term.Backend {
		local := cfg.Terminal
		if local == nil {
			local = agenthost.Current(cfg.Home)
		}
		// a runner's terminal is read and typed into over its link, and a shell or command beside an agent opens on its folder's machine
		return &term.Machines{Local: local, Remote: runners, Machine: d.nodes.MachineOf}
	})
	d.tchan.Relay = d.nodes
	d.tchan.RunnerTerminals = d.nodes.RunnerTerminals
	d.logins.Self, d.logins.Remote = d.nodes.Self, nodes.Logins{R: d.nodes}
	d.ghLogins.Self, d.ghLogins.Remote = d.nodes.Self, nodes.GitHubLogins{R: d.nodes}
	d.nodes.GitHubChanged = d.githubChanged
	d.nodes.GitHubConnected = d.githubConnected
	d.nodes.GitHubDropLocal = func(person string, through int64) error {
		err := d.ghLogins.DropLocal(person, &through)
		if err == nil {
			d.reportOwnGitHub()
		}
		return err
	}
	d.nodes.CopiesChanged = d.nodesChanged
	d.tchan.Missing = func() map[string]string { e := d.readsEnv(); return e.Installable() }
	d.holds = &inputhold.Store{DB: d.db, Changed: d.tchan.HoldersChanged}
	d.tchan.Holds = d.holds
	d.webtabs = cfg.WebTabs
	if d.webtabs == nil {
		d.webtabs = webtab.New()
	}
	d.presence = presence.New()
	d.presence.Changed = d.githubChanged
	d.presence.Phone = d.phoneDevice
	d.screens = d.screenHub()
	d.webtabs.Hooks = webtab.Hooks{
		RelayPages: d.relayPagesAvailable,
		Log:        d.cfg.Log,
		Runner: func(agent string) (string, bool) {
			if d.screens.Node == nil {
				return "", false
			}
			node := d.screens.Node(agent)
			return node, node != "" && (d.nodes.Direct(node) || d.nodes.IsLinked(node) && d.relayPagesAvailable())
		},
		Hold: d.screens.HoldTab,
		Continue: func(agent, endpoint string, use uint64) error {
			return d.screens.GiveBackTab(agent, use, func() error { return browser.EmptyTyped(endpoint) })
		},
		Unhold:   d.screens.GiveBackLeftTab,
		Empty:    browser.EmptyTyped,
		Held:     func(agent string) string { return d.screens.HeldTab(agent) },
		Stopped:  func(agent string) bool { return d.screens.Stopped(agent) },
		Gone:     func(agent string) { d.screens.TabGone(agent) },
		Moved:    func(agent string) { d.screens.TabMoved(agent) },
		Reopened: func(agent string) { d.screens.Reopened(agent) },
		Machine:  d.ownName,
		Owner: func() string {
			k, _ := actor.Owner(d.db)
			return k
		},
		Seat: webtab.PersonSeats(d.db),
		Meter: func(device string) (in, out func(int)) {
			m := d.traffic.Pipe(traffic.DeviceKind(d.deviceKind(device)))
			return m.In, m.Out
		},
		Changed: func(agent string) {
			d.screens.TabGone(agent)
			go d.screens.Follow(agent)
			if d.screens.Changed != nil {
				d.screens.Changed(agent)
			}
		},
	}
}

// catchUp takes in what happened while no daemon ran, before the first call is served, and lends the board to the home's readers.
func (d *Daemon) catchUp() {
	cfg := d.cfg
	// The stored leases come back before the spool, so a turn that ended while no daemon ran frees its holds.
	if err := d.leases.Adopt(); err != nil {
		cfg.Log("  leases: adopting: %v", err)
	}
	d.ingestSpool()                                                         // what hooks left while no daemon ran, before the first call is served
	if home := paths.DBFile(cfg.Home); filepath.Clean(cfg.DBFile) == home { // a -db elsewhere is not the file the home's readers open
		d.lent = store.Lend(home, d.db)
	}
	// Before the socket takes a call: without the founder key it would serve no founder call.
	if cfg.EnsureFounderKey != nil && !cfg.EnsureFounderKey() {
		cfg.Log("founder key: could not make one - the socket will serve no owner call")
	}
}

// wirePush makes the push sender, which sends while this master is signed in as an owner machine.
func (d *Daemon) wirePush() {
	d.push = push.New(dbpkg.DeviceStore{DB: d.db}, func() (accountsrv.Kept, bool) {
		k, ok := accountsrv.Load(d.cfg.Home)
		return k, ok && k.Owner
	})
	d.push.Log = d.cfg.Log
	d.push.Client = d.account
	d.push.Owner = func() (string, error) { return actor.Owner(d.db) }
}

// wireDevices makes the paired devices, with the network listener only.
func (d *Daemon) wireDevices() {
	cfg, db := d.cfg, d.db
	if cfg.Listen == "" {
		return
	}
	d.dev = devices.NewProved(dbpkg.DeviceStore{DB: db, ReplacedRegistration: d.unenrollRegistration}, protected.New(cfg.Home))
	d.dev.Log, d.dev.Self = cfg.Log, d.nodes.Self
	d.dev.Sharing = d.shareRow
	d.dev.BeforeRevoke = func(device string) {
		if node, err := d.nodeOfDevice(device); err == nil {
			if had, err := owners.EndShare(protected.New(cfg.Home), node); err != nil {
				cfg.Log("nodes: %s: its approval to share was not ended: %v", node, err)
			} else if had.State == owners.ShareWaiting {
				d.withdrawShareAsk(node)
			}
			if _, err := d.nodes.Reclaim(node, "its device was revoked"); err != nil {
				cfg.Log("nodes: %s: its sessions were not taken back: %v", node, err)
			}
			// Its row goes with the device: what still names it would wait for a machine that is not coming back.
			if err := d.forgetMachine(node); err != nil {
				cfg.Log("nodes: %s: what names it was not cleared: %v", node, err)
			}
		}
	}
	d.dev.Update, d.dev.Renamed = d.updateDevice, d.nodesChanged
	d.dev.UpdateCLI, d.dev.CLIUpdate = d.startCLIUpdate, d.readCLIUpdate
	d.dev.InstallCLI = d.startCLIInstall
	d.dev.NodeDevice = func(node string) (string, error) {
		return dbpkg.DeviceOfNode(d.db, node)
	}
	d.nodes.CLIVersions = func(node string, versions map[string]string) {
		for vendor, version := range versions {
			d.cliUpdates().Reported(node, vendor, version)
		}
	}
	d.nodes.CLIFactsChanged = func(string) { d.nodesChanged(); d.refreshAgentViews() }
	d.dev.MakeMaster = d.makeMaster
	d.wirePairActions()
	d.dev.WorksFor, d.dev.FirstOwner = d.worksFor, d.firstOwner
	d.dev.LoginOwnerOf = d.nodes.LoginOwnerOf
	d.dev.PushPlatforms = d.push.Platforms
	d.wireRelay()
	d.recoverPeople()
	d.logOutRemoved()
}

// forgetMachine clears what names node, a machine that is leaving: a task's machine, a workspace's machine and an agent's last machine.
func (d *Daemon) forgetMachine(node string) error {
	if err := team.ForgetMachine(d.db, node, d.nodes.Self); err != nil {
		return err
	}
	if err := githubconn.DeleteNode(d.db, node); err != nil {
		return err
	}
	return dbpkg.ForgetNode(d.db, node)
}

// makeMaster asks the runner of device to take over as the master. With stopSharing this computer's Share goes off once it has.
func (d *Daemon) makeMaster(device string, stopSharing bool) error {
	node, err := d.nodeOfDevice(device)
	if errors.Is(err, sql.ErrNoRows) {
		return rpc.Refused("only a Mac or a server that joined can be made the main computer", "kind", "")
	} else if err != nil {
		return fmt.Errorf("the node of device %s: %w", device, err)
	}
	if _, err := d.nodes.Runner(node); err != nil {
		return rpc.Refused("it is not linked to this main computer now", "node", "")
	}
	if _, _, _, _, err := d.canHandOver(node); err != nil { // the runner would only find it out after answering
		return err
	}
	row, _, err := actions.Begin(d.db, actions.KindMakeMain, node, "", "taking over", map[string]any{"from": d.nodes.Self, "stop_sharing": stopSharing}, time.Now().Unix())
	if err != nil && !errors.Is(err, actions.ErrRunning) {
		return err
	}
	if errors.Is(err, actions.ErrRunning) {
		return rpc.Refused("a machine is being made the main computer already", "state", "")
	}
	// The row ends here when the machine refuses; made the main computer it carries the row, running, in the copy of the board it
	// takes over from, and ends it as done as it starts (applyPromotion).
	if _, err := d.nodes.Call(node, "runner.promote", nil); err != nil {
		var refused *rpc.Error
		if !errors.As(err, &refused) { // not answered: it may have taken over, and the board it carries says so; the sweep ends the row if not
			return err
		}
		said := d.nodeLabel(node) + " could not take over as the main computer: " + devices.RefusalOf(err)
		if _, endErr := actions.End(d.db, row.ID, actions.Failed, said, time.Now().Unix()); endErr != nil {
			d.cfg.Log("make main: the failure of %s was not recorded: %v", node, endErr)
		}
		d.nodesChanged()
		return err
	}
	return nil
}

// wireStream makes the stream hub, the process tracker and the local server.
func (d *Daemon) wireStream() {
	cfg, db := d.cfg, d.db
	d.hub = stream.NewHub()
	d.hub.Log = &stream.Log{DB: db}
	d.deviceAsks = newDeviceAsks(protected.New(cfg.Home), d.hub.DeviceAskChanged)
	d.deviceAsks.db = db
	if err := d.deviceAsks.load(); err != nil {
		cfg.Log("device asks: the asks kept were not read: %v", err)
	}
	d.deviceAsks.notify = d.push.Put
	views := &reads.Env{DB: db, Home: cfg.Home}
	d.hub.Render, d.hub.Hides, d.hub.Shown = views.EventFor, views.EventHidden, views.ShownAs
	if d.logins != nil { // a login's state moving is an account.changed on the accounts topic
		d.logins.Changed = d.loginMoved
	}
	if cfg.Watch || cfg.Load != nil { // made before the servers that read them; started below
		d.load = cfg.Load
		if d.load == nil {
			d.load = &procload.Tracker{Home: cfg.Home, Log: func(s string) { cfg.Log("%s", s) }}
		}
		d.load.DB, d.load.Panes = db, d.agentPanes
		d.load.Measured = func(at int64, pct float64, cores int) { d.nodes.Measured(d.nodes.Self, at, pct, cores) }
		if d.load.SimulatorOf == nil {
			d.load.SimulatorOf = func(start int64) string {
				a, err := agentload.SimulatorOf(db, start)
				if err != nil {
					cfg.Log("load: whose the simulator is: %v", err)
				}
				return a
			}
		}
	}
	d.hclock = &reads.HealthClock{}
	t := d.typing().Term
	// No holder of the agent's here, no Chat session: that file check spares the terminal host a call per row.
	d.headless = func(agent, handle string) bool { return chatterm.Running(cfg.Home, agent) && t.Headless(handle) }
	d.cleaner = d.orphans()
	d.seeSignIn()
	d.local = d.newServer("local")
	d.seedHealth()
	d.armPause()  // a pause kept across a restart still ends at its until
	d.askShares() // the last of what an ask is told through is made
}

// firstLook builds the watcher and takes its first look, a silent baseline, with Watch on.
func (d *Daemon) firstLook() *watcher.Watcher {
	cfg, db := d.cfg, d.db
	if !cfg.Watch {
		return nil
	}
	// The watcher's first look is a silent baseline, so it is taken before anything serves: else a client's write before it is in the
	// baseline and never sent.
	proposalSignature := watcher.ProposalSignature(cfg.Home)
	d.settled = &watcher.Settled{Reads: &reads.Env{DB: db, Home: cfg.Home, Delivery: cfg.Delivery, Headless: d.headless, Views: &d.views}}
	batches := &watcher.Batches{Still: d.settled.Since, Reads: &reads.Env{DB: db, Home: cfg.Home, LoginNeedFor: cfg.LoginNeedFor, OfflineDevices: d.offlineDevices}, Devices: dbpkg.DeviceStore{DB: db}, Put: d.push.Put,
		Owner: func() (string, error) { return actor.Owner(db) }}
	if d.dev != nil {
		d.dev.Held = batches.Held
	}
	w := &watcher.Watcher{DB: db, Emit: d.push.Tee(d.hub.Append), Log: cfg.Log, Signature: func() string {
		return proposalSignature() + "/" + watcher.ForYouSignature(db) + "/" + d.offlineSignature() + "/" + d.signInSignature()
	},
		Detectors: []watcher.Detector{&watcher.Tasks{Reads: &reads.Env{DB: db, Home: cfg.Home, AgentAway: d.agentAway}}, &watcher.Agents{Reads: &reads.Env{DB: db, Home: cfg.Home, Delivery: cfg.Delivery, Headless: d.headless, Views: &d.views}}, &watcher.AgentDetails{Reads: &reads.Env{DB: db, Home: cfg.Home}}, watcher.People(), watcher.Workspaces(), watcher.Nodes(), &watcher.Notifications{Reads: &reads.Env{DB: db, Home: cfg.Home, OfflineDevices: d.offlineDevices}}, &watcher.Inbox{Reads: &reads.Env{DB: db, Home: cfg.Home}},
			&watcher.Proposals{Reads: &reads.Env{DB: db, Home: cfg.Home}},
			&watcher.ForYou{Reads: &reads.Env{DB: db, Home: cfg.Home, Delivery: cfg.Delivery, AgentAway: d.agentAway, AgentAwaySince: d.agentAwaySince, LoginNeedFor: cfg.LoginNeedFor, OfflineDevices: d.offlineDevices}, OfflineKnown: d.offlineKnown}, &watcher.Prefs{}, &watcher.Office{},
			&watcher.Chat{Panes: d.paneRuns, Tail: d.paneTail, Log: cfg.Log, RunChanged: d.runChanged},
			&watcher.ChatLines{Reads: &reads.Env{DB: db, Home: cfg.Home, Delivery: cfg.Delivery, AgentAway: d.agentAway}},
			&watcher.Replies{Reads: &reads.Env{DB: db, Home: cfg.Home}, Put: d.push.Put}, d.settled, batches}}
	w.Scan()
	return w
}

// listen opens the network listener, then the local socket; a failure has let go of everything Start took.
func (d *Daemon) listen() error {
	cfg := d.cfg
	if cfg.Listen != "" { // before the local socket serves, so no call reads d.net while it is set
		n, err := listenNetwork(cfg, d)
		if err != nil {
			d.Close()
			return err
		}
		n.startRelay()
		if d.moves() {
			if err := d.keepOwnDoor(); err != nil {
				cfg.Log("master: its door was not kept: %v", err)
			}
		}
	}
	if cfg.SocketFile == "" {
		return nil
	}
	ln, err := listenUnix(cfg.SocketFile)
	if err != nil {
		d.unplace()
		if d.lent != nil {
			d.lent()
		}
		d.db.Close()
		d.stopCopy()
		d.serving.Release()
		if d.single != nil {
			d.single.Release()
		}
		return err
	}
	d.ln = ln
	d.wg.Add(1)
	go d.acceptLocal(d.local)
	return nil
}

// runLoops starts the loops every daemon runs, each ended by Close.
func (d *Daemon) runLoops() {
	cfg := d.cfg
	if d.hooks != nil {
		d.wg.Add(1)
		go d.spoolLoop()
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.hub.Run(d.stop, cfg.Log)
	}()
	d.wg.Add(1)
	go d.healthLoop()
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.logins.RetireLoop(d.stop, func() []string { return paths.ListAccounts(d.cfg.Home) }, procload.ConfigInUse)
	}()
	d.wg.Add(1)
	go d.looksLoop()
	d.wg.Add(1)
	go d.githubChecks()
	d.wg.Add(1)
	go d.ownAuthorLoop()
	d.wg.Add(1)
	go d.promptSweepLoop()
	d.wg.Add(1)
	go d.dropsSweepLoop()
	d.wg.Add(1)
	go d.tallyLoop()
	d.wg.Add(1)
	go d.updateActionsLoop()
	d.wg.Add(1)
	go d.devicesLoop()
	d.wg.Add(1)
	go d.invitesLoop()
	d.wg.Add(1)
	go d.removalsLoop()
	d.wg.Add(1)
	go d.putBackLoop()
	if d.dev != nil {
		d.wg.Add(1)
		go d.stepLoop()
	}
	d.wg.Add(1)
	go func() { // the runners' copy of the shared skills, commands and subagents
		defer d.wg.Done()
		d.nodes.WatchShared(d.stop)
	}()
	d.wg.Add(1)
	go func() { // the Chat holders on runners, served here as if they ran here
		defer d.wg.Done()
		ctx, cancel := context.WithCancel(context.Background())
		go func() { <-d.stop; cancel() }()
		(&chatrelay.Relays{Home: cfg.Home, Runners: d.nodes, Log: cfg.Log}).Run(ctx, time.Second)
	}()
	d.wg.Add(1)
	go d.usageLoop()
	d.wg.Add(1)
	go func() { // once per folder: the changes of tasks finished before the daemon recorded them, from their commit subjects
		defer d.wg.Done()
		taskwrites.FillRecordedChanges(d.db, cfg.Home, cfg.Log)
	}()
	// A logged-in account whose CLI has not run yet holds no model list, and the model menu offers its tool nothing; placement
	// reads the lists too.
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		team.KeepModelLists(cfg.Home, func() []string { return team.LoggedInNames(cfg.Home, d.stop) }, d.stop, cfg.Log)
	}()
	if cfg.MacAsks && runtime.GOOS == "darwin" {
		d.wg.Add(1)
		go d.macAsks()
	}
}

// runWatch starts push delivery, the optional watcher, the process tracker, and the check that frees the leases of gone processes.
func (d *Daemon) runWatch(w *watcher.Watcher) {
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		d.push.Run(d.stop)
	}()
	if w != nil {
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			w.Run(d.stop)
		}()
	}
	// The tracker only reads: it runs for the load gate (Load) even where the watcher does not.
	if d.load != nil {
		d.wg.Add(1)
		go func() {
			defer d.wg.Done()
			d.load.Run(d.stop)
		}()
	}
	d.wg.Add(1)
	go func() { // each device's minutes, the master's and its runners', written once ended; held while the master hands over
		defer d.wg.Done()
		sysres.Loop(d.stop, procload.Every, func(now int64) {
			if d.master.writes.Enter() != nil {
				return
			}
			defer d.master.writes.Leave()
			d.nodes.Devices.Flush(now)
		})
	}()
	d.wg.Add(1)
	go func() { // a command's lease whose processes are gone is freed even where the processes are not sampled
		defer d.wg.Done()
		sysres.Loop(d.stop, procload.Every, func(int64) {
			var procs []procload.Proc
			if d.load != nil {
				if v, ok := d.load.View(); ok {
					procs = v.Processes
				}
			}
			d.leases.Check(procs)
		})
	}()
}

// runMastership starts a master's watch that no machine of the owner is master above it (watchOutranked).
func (d *Daemon) runMastership() {
	if !d.moves() {
		if d.checking() { // with no door and no copy there is none to ask
			d.noneFound()
		}
		close(d.master.checked)
		return
	}
	d.wg.Add(1)
	go d.watchOutranked()
}
