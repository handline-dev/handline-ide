package daemon

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"slices"
	"time"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/accounts/usagepoll"
	"github.com/handline/handline/go/agentctl/agent/codex"
	dbpkg "github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/fresheyes"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/internal/chatterm"
	"github.com/handline/handline/go/internal/filerw"
	"github.com/handline/handline/go/internal/hooks"
	"github.com/handline/handline/go/internal/macask"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/placement"
	"github.com/handline/handline/go/internal/proposalwrites"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/transcript"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/lock"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/version"
	"github.com/handline/handline/go/protocol/authority"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/leasestore"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/runs"
	"github.com/handline/handline/go/scheduler/session"
	"github.com/handline/handline/go/taskboard/attachments"
)

const (
	// What a turn's or session's end gives back of the agent's leases: its holds only, or its commands' leases too.
	holdsOnly = true
	allLeases = false
)

// Start wires the daemon's parts in order and starts serving: the board, the cluster, the hooks and leases, the prompts and
// terminals, the devices and the stream, the listeners, then the loops.
func Start(cfg Config) (*Daemon, error) {
	cfg, err := cfg.withDefaults()
	if err != nil {
		return nil, err
	}
	single := lock.TakeSingleton(cfg.Home, daemonLock)
	if single == nil {
		return nil, errors.New("another daemon holds this home: not starting a second")
	}
	held := false
	var serving *store.Serving
	defer func() {
		if !held {
			serving.Release()
			single.Release()
		}
	}()
	db, serving, err := openBoard(cfg)
	if err != nil {
		return nil, err
	}
	d := &Daemon{cfg: cfg, db: db, started: time.Now(), conns: map[net.Conn]struct{}{}, stop: make(chan struct{}), master: newMastership()}
	d.inviteWake = make(chan struct{}, 1)
	d.wireTurns()
	if err := d.wireNodes(); err != nil {
		db.Close()
		return nil, err
	}
	d.wireBoardCopy()
	d.opened()
	d.wireHooks()
	d.wireLeases()
	d.wirePrompts()
	d.wireTerminals()
	d.single, d.serving, held = single, serving, true
	d.catchUp()
	d.wirePush()
	d.wireDevices()
	d.wireStream()
	w := d.firstLook()
	if err := d.listen(); err != nil {
		return nil, err
	}
	d.runLoops()
	d.runWatch(w)
	d.runMastership()
	cfg.Log("handlined %s serving %q", version.Sha, cfg.SocketFile)
	return d, nil
}

// withDefaults fills what a caller left unset and checks the listener's flags.
func (cfg Config) withDefaults() (Config, error) {
	if cfg.Log == nil {
		cfg.Log = func(string, ...any) {}
	}
	if cfg.Auth == nil {
		cfg.Auth = authority.New(cfg.Home)
	}
	if cfg.machine == nil {
		cfg.machine = &machineView{}
	}
	if cfg.plain() && cfg.Listen != "" {
		addr, err := plainAddr(cfg.Listen, cfg.ifaces)
		if err != nil {
			return cfg, err
		}
		cfg.Listen = addr
	}
	if _, _, err := net.SplitHostPort(cfg.Advertise); cfg.Advertise != "" && err != nil {
		return cfg, fmt.Errorf("-advertise %q is host:port: %w", cfg.Advertise, err)
	}
	if (cfg.CertFile == "") != (cfg.KeyFile == "") {
		return cfg, errors.New("the network listener takes -cert and -key together, or neither (plain HTTP, no certificate)")
	}
	return cfg, nil
}

// serveBoard opens the board for serving; the tests swap it for one that starts from a migrated copy.
var serveBoard = store.Serve

// openBoard opens the board to serve, with its owner, this machine's node and a promotion applied. The serve lock is returned with any
// error once taken, for the caller to release.
func openBoard(cfg Config) (*sql.DB, *store.Serving, error) {
	if err := PutBoardBack(cfg.Home, cfg.DBFile, cfg.Log); err != nil {
		return nil, nil, fmt.Errorf("put back the board set aside for a main computer: %w", err)
	}
	// After the put-back, which restores an old install's board: only a home with no board at all is new.
	_, statErr := os.Stat(cfg.DBFile)
	newInstall := errors.Is(statErr, fs.ErrNotExist)
	db, serving, err := serveBoard(cfg.DBFile)
	if err != nil {
		return nil, serving, err
	}
	guardReads(db, cfg)
	if err := ensureOwner(db, ownerName); err != nil {
		db.Close()
		return nil, serving, err
	}
	if err := keepOwnNode(db, cfg.Home); err != nil {
		db.Close()
		return nil, serving, err
	}
	if err := store.AttachOwners(db, cfg.Home); err != nil {
		db.Close()
		return nil, serving, err
	}
	if err := applyPromotion(db, cfg.Home, joined.NodeIDOf(cfg.Home), time.Now()); err != nil {
		db.Close()
		return nil, serving, fmt.Errorf("take over as the main computer: %w", err)
	}
	if newInstall {
		if err := startSandboxOn(protected.New(cfg.Home)); err != nil {
			cfg.Log("sandbox: a new install's agents start unconfined because the default was not kept: %v", err)
		}
	}
	if err := keepFounder(db, protected.New(cfg.Home)); err != nil {
		cfg.Log("founder key: whose it is was not kept, so its calls act as the first person until a start keeps it: %v", err)
	}
	if err := fillProved(db, protected.New(cfg.Home)); err != nil {
		cfg.Log("devices: the pairings and owner roles were not copied to the protected store, so devices paired before are refused until a start copies them: %v", err)
	}
	return db, serving, nil
}

// wireTurns has the turn tracker name a terminal's agent, keep its transcript rows and mark an interrupted turn.
func (d *Daemon) wireTurns() {
	cfg, db := d.cfg, d.db
	if cfg.Turns == nil {
		return
	}
	cfg.Turns.Agent = func(handle string) string { a, _ := dbpkg.AgentOfTerminal(db, handle); return a }
	rows := func(agent, session, parent string) func([]byte) {
		if !chatterm.Running(cfg.Home, agent) && !codexSession(cfg.Home, db, agent) {
			return nil
		}
		return func(line []byte) {
			if err := transcript.RecordUnder(db, agent, parent, line); err != nil {
				cfg.Log("  turns: %s: transcript row not stored: %v", agent, err)
			}
		}
	}
	cfg.Turns.Lines = func(agent, session string) func([]byte) { return rows(agent, session, "") }
	cfg.Turns.SubLines = rows
	cfg.Turns.Interrupted = func(agent string) {
		if err := hooks.MarkInterrupted(db, cfg.Home, agent); err != nil {
			cfg.Log("  turns: %s: %v", agent, err)
		}
	}
}

func codexSession(home string, db *sql.DB, agent string) bool {
	account, err := team.CurrentAccount(db, agent)
	return err == nil && account != "" && team.AccountVendor(home, account) == codex.Vendor
}

// wireNodes makes the registry of the runners linked to this master and the placer that picks a session's machine.
func (d *Daemon) wireNodes() error {
	cfg, db := d.cfg, d.db
	d.nodes = nodes.New(db, cfg.Home)
	d.nodes.RelayKeys = d.cachedRelayKeys
	d.nodes.Door = d.doorList
	d.nodes.Log = cfg.Log
	d.nodes.Self, d.nodes.Version = joined.NodeIDOf(cfg.Home), version.Sha
	d.looks.stale = make(chan struct{}, 1)
	d.nodes.Own, d.nodes.OwnLoad = d.ownBeat, d.ownLoad
	d.nodes.ShareOf = func(node string) (nodes.Share, error) { return settingsreg.ShareOf(cfg.Home, db, node) }
	d.nodes.LeaseWaiting = func() bool {
		return d.leases != nil && slices.ContainsFunc(d.leases.View(), func(p leases.Pool) bool { return len(p.Queue) > 0 })
	}
	d.nodes.OwnLogins = func() map[string]bool { return d.ownLook().logins }
	d.nodes.Gate = &d.master.writes
	d.nodes.Devices = &procload.Devices{DB: db, Log: func(s string) { cfg.Log("%s", s) }}
	d.app.machine, d.app.readyChanged, d.app.connected = d.ownName, d.nodesChanged, d.followChannel
	d.app.appReported = func(version string, update *runner.AppUpdating) {
		d.updates.appReported(d.nodes.Self, version, update)
	}
	d.nodes.AppReported, d.nodes.PressAsked = d.updates.appReported, d.carriedUpdateAsked
	if err := d.readNumber(); err != nil {
		return err
	}
	d.unplace = gitrun.Place(d.nodes.Where)      // git reads of a project on a runner go there
	if exe, err := os.Executable(); err == nil { // a runner of this platform on another version is handed this build
		if d.nodes.Build, err = nodes.OpenBuild(paths.Resolved(exe)); err != nil {
			cfg.Log("the build this main computer runs is not handed to its runners: %v", err)
		}
	}
	d.wireNodeReports()
	placer := &placement.Placer{DB: db, Reg: d.nodes, Log: cfg.Log}
	d.nodes.Placer = placer
	d.placer = placer
	d.nodes.Turns = cfg.Turns
	return nil
}

// wireNodeReports takes in what a runner reports: its accounts, their usage, the tokens spent and the transcript rows.
func (d *Daemon) wireNodeReports() {
	cfg, db := d.cfg, d.db
	d.nodes.AccountFor = team.Accounts{Home: cfg.Home}.OfMachine
	d.nodes.LoginMoved = func(account string) {
		d.seatsFollow(account)
		d.recheckWaitingWork()
	}
	d.nodes.StopLocal = func(agent string) (bool, string) {
		if stop := d.env().StopSession; stop != nil {
			return stop(agent)
		}
		return false, "the lifecycle is not running"
	}
	d.nodes.Idle = func(agent string) {
		if act := d.env().ActNow; act != nil {
			act(agent)
		}
	}
	d.nodes.Reading = func(acct string, b runner.BeatReading) {
		if (&usage.Env{Home: cfg.Home}).Read(acct).Unmetered {
			return
		}
		now := time.Now().Unix()
		r := usage.Reading{Account: acct, At: now - max(0, b.AgeS)} // by this clock: the runner's may differ
		if b.SaidAgeS != nil {
			r.Said = now - max(0, *b.SaidAgeS)
		}
		for _, w := range b.Windows {
			r.Windows = append(r.Windows, usage.ReadingWindow{Minutes: w.Minutes, Pct: w.Pct, Reset: w.Reset})
		}
		if x := b.Extra; x != nil {
			r.Extra = &usage.Extra{On: x.On, Cap: x.Cap, Spent: x.Spent, Currency: x.Currency}
		}
		usage.RecordNewer(cfg.Home, r)
		if b.Plan != "" { // a plan the runner's files name stands as the account's, unless the one held was given later
			if _, err := (team.Accounts{Home: cfg.Home}).RecordPlan(acct, b.Plan, "", cmp.Or(r.Said, r.At)); err != nil {
				cfg.Log("  nodes: %s: its plan not recorded: %v", acct, err)
			}
		}
		if err := usagepoll.AnsweredBy(db, acct, r.At); err != nil {
			cfg.Log("  nodes: %s: the ask to read it not cleared: %v", acct, err)
		}
	}
	d.nodes.AskedAt = func(acct string) int64 { return usagepoll.AskedAt(db, acct) }
	// a login here that a real turn could not earn back leaves the account to a runner's
	recoverer := &lifecycle.Recoverer{Home: cfg.Home}
	d.nodes.Polled = func(acct string) bool {
		return (team.Accounts{Home: cfg.Home}).LoggedIn(acct) && !recoverer.NeedsRelogin(acct)
	}
	d.nodes.Tokens = func(node, account string, raw json.RawMessage) error {
		var calls []usage.Call
		if err := json.Unmarshal(raw, &calls); err != nil {
			return rpc.BadRequestError("calls are the calls read: "+err.Error(), "calls", rpc.InvalidParams)
		}
		return (&usage.Env{Home: cfg.Home}).SaveCalls(db, account, node, calls)
	}
	d.nodes.MacAsk = func(node string, row macask.Row) error { return dbpkg.KeepMacAsk(db, row.Kept(node)) }
	// A Chat holder or a Codex session keeps its steps for chat on the master.
	d.nodes.Transcript = func(agent string, at int64, rows []transcript.Row) {
		chat, err := dbpkg.RunsChat(db, agent)
		if err != nil {
			cfg.Log("  nodes: %s: transcript rows not kept, how its session runs could not be read: %v", agent, err)
			return
		}
		if !chat && !codexSession(cfg.Home, db, agent) {
			return
		}
		if err := transcript.Write(db, agent, at, rows); err != nil {
			cfg.Log("  nodes: %s: transcript rows not stored: %v", agent, err)
		}
	}
}

// wireBoardCopy starts the copy of the board the owner's runners keep, when this daemon keeps one.
func (d *Daemon) wireBoardCopy() {
	cfg := d.cfg
	if !cfg.BoardCopy {
		return
	}
	id, err := boardID(d.db)
	var c *boardcopy.Copier
	if err == nil {
		c, err = boardcopy.Start(cfg.DBFile, boardcopy.Dir(cfg.Home), id)
	}
	if err != nil {
		cfg.Log("handlined: the board's copy did not start, so no runner keeps one and the WAL is checkpointed only past %d pages: %v",
			store.AutoCheckpointPages, err)
		return
	}
	d.copier = c
	d.nodes.Copy = &nodes.Copy{Dir: boardcopy.Dir(cfg.Home), Stores: d.stores.Held,
		StoreDir: func(person string) string { return boardcopy.StoreDir(cfg.Home, person) }}
	d.wg.Add(1)
	go d.copyStores()
}

// opened keeps this master's own device and the cluster's name, and gives the open board to the parts built before it.
func (d *Daemon) opened() {
	cfg := d.cfg
	if d.moves() {
		if err := d.ensureOwn(); err != nil {
			cfg.Log("master: no device of its own, so a newer main computer cannot take this one back as a runner: %v", err)
		}
	}
	if err := adminwrites.EnsureClusterName(d.db); err != nil {
		cfg.Log("cluster: no name given: %v", err)
	}
	if cfg.OnOpen != nil {
		cfg.OnOpen(d.db, d.env(), d.nodes)
	}
}

// wireHooks makes the hook recorder and what it tells of a hook: a background task, a subagent, a turn's end.
func (d *Daemon) wireHooks() {
	cfg, db := d.cfg, d.db
	d.hooks = &hooks.Recorder{DB: db, Home: cfg.Home, Log: cfg.Log, Turns: cfg.Turns, Elsewhere: d.nodes.Elsewhere}
	hookEnv := &session.Env{DB: db, Home: cfg.Home}
	d.hooks.Nudge = hookEnv.FounderNudge
	d.hooks.Limits = team.HooklessLimits{Home: cfg.Home}
	files := attachments.New(cfg.Home)
	d.files = &filerw.Env{DB: db, Log: cfg.Log, Home: cfg.Home, Folders: func() ([]string, error) { return team.OpenFolders(db) },
		Attachments: &filerw.Attachments{Dir: files.Dir, Chunk: files.Chunk}}
	d.hooks.Background = func(agent string, raw map[string]any) {
		_ = hookEnv.NoteBackground(agent, raw)
		d.files.Touched(agent, raw) // names the agent on a shared doc its edit changed
	}
	d.hooks.Subagent = func(agent, session string, c hooks.SubagentCall) (string, error) {
		m := dbpkg.SubagentMeta{Description: c.Description, Type: c.Type, Background: c.Background}
		return (&usage.Env{Home: cfg.Home}).StartSubagent(db, agent, session, time.Now().Unix(), m, c.Defined)
	}
	d.hooks.FreshEyes = func(agent, session, toolUseID string, pictures []string) error {
		return fresheyes.RecordStart(db, agent, session, toolUseID, pictures, time.Now().Unix())
	}
	d.hooks.TurnEnded = func(agent, kind string) {
		proposalwrites.TurnEnded(agent)
		d.screenEnv().EndControl(agent) // an Allow until Stop ends with the turn
		if key, err := paths.AgentKeyIn(db, agent); err != nil || key == "" {
			cfg.Log("carry: %s's turn: no agent key: %v", agent, err)
		} else if kind == "Stop" { // a failed turn or a session's end leaves the carry for the next launch to give again
			if err := dbpkg.EndCarry(db, key, time.Now().Unix()); err != nil { // the first turn of a lead that carried chats on ends the loading
				cfg.Log("carry: %s's turn: %v", agent, err)
			}
		}
		d.screens.Unstop(agent) // an owner's stop of its screens lasts until its next task
		// A hold lasts the turn; a session's end also ends the commands' leases its hl use processes did not give back, and lets go of
		// its web tabs.
		if kind == "SessionEnd" {
			d.leases.ReleaseAgent(agent, "", allLeases, "the session ended")
			d.webtabs.Ended(agent)
		} else {
			d.leases.ReleaseAgent(agent, "", holdsOnly, "the turn ended")
		}
		if kind == "Stop" {
			if err := team.ModelWorked(db, cfg.Home, agent); err != nil {
				cfg.Log("model refusals: %s's turn: %v", agent, err)
			}
			if act := d.env().ActNow; act != nil {
				act(agent)
			}
		}
		if kind == "StopFailure" {
			noteRefusal(db, cfg.Home, agent, cfg.Log)
			if act := d.env().ActNow; act != nil { // its login or billing stall is decided now, not at the next tick
				act(agent)
			}
		}
	}
}

// wireLeases makes the port leases and the shared runs' turns.
func (d *Daemon) wireLeases() {
	cfg := d.cfg
	ls := leasestore.Store{DB: d.db}
	d.leases = &leases.Manager{Log: cfg.Log, Store: ls, WorkspaceOf: ls.WorkspaceOf}
	d.runs = &runs.Book{DB: d.db, Log: cfg.Log, SharesHeavy: d.nodes.SharesHeavy,
		HeavyCommands: func(ws int64) ([]string, error) { return dbpkg.HeavyCommands(d.db, ws, time.Now()) }}
	d.leases.Shared, d.leases.Named = d.runs.Shared, d.runs.Named
	d.leases.Tasks = leaseTasks{d}
	d.leases.MaxHold = leases.MaxHold
	d.leases.Tell = d.tellLease
}
