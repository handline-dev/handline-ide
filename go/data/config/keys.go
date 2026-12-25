package config

// What a new agent runs on when nothing sets it, and the efforts there are, least first.
const (
	BuiltinModel  = "sonnet"
	BuiltinEffort = "medium"
)

var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// The values of the choice settings.
const (
	// A person's account_split (team.AccountSplitOf): the daemon places and moves the agents on their accounts, or never does, and an agent
	// stays on the account it is on and waits at its wall (a person's move still goes).
	SplitAuto   = "auto"
	SplitManual = "manual"

	// ReadsNoDeadline is the value of ReadDeadline that sets none; any other is a time.ParseDuration text.
	ReadsNoDeadline = "off"

	// DefaultPaceAheadPts is PaceAheadPts's value when none is set.
	DefaultPaceAheadPts = "10"

	PolicyPace = "pace"
	PolicyFast = "fast"

	AwakeOff     = "off"
	AwakeOn      = "on"
	AwakeWorking = "working"

	ShareAlways = "always"
	ShareBusy   = "busy"
	ShareNever  = "never"

	// The values of a machine's lend (settingsreg.LendKey): while the machine is idle, always, or never.
	LendIdle   = "idle"
	LendAlways = "always"
	LendNever  = "never"
)

const (
	on  = true
	off = false
)

func flag(name string, def bool) Flag { return Flag{Key{Name: name, Kind: Bool, Default: def}} }

// choice is a setting of one of choices, the first of them its default.
func choice(name string, choices ...string) Word {
	return Word{Key{Name: name, Kind: Choice, Choices: choices, Default: choices[0]}}
}

func text(name, check string, def any) Word {
	return Word{Key{Name: name, Kind: Text, Check: check, Default: def}}
}

func effort(name string) Word {
	return Word{Key{Name: name, Kind: Choice, Choices: Efforts, Default: BuiltinEffort, Check: EffortName}}
}

var (
	// NewModel and NewEffort are the model and effort a new agent gets when it is registered with none, by its vendor; a vendor not here
	// has none to set. A model of "" is the CLI's own default.
	NewModel = map[string]Word{
		"claude": text("default_model_claude", ModelName, BuiltinModel),
		"codex":  text("default_model_codex", ModelName, ""),
	}
	NewEffort = map[string]Word{
		"claude": effort("default_effort_claude"),
		"codex":  effort("default_effort_codex"),
	}

	// CompactAtTaskEnd: once the context passes the compact line, nothing more is typed into a running turn (it goes to the fresh
	// session), and a task in progress closes before the compact runs. Global and per agent.
	CompactAtTaskEnd = flag("compact_at_task_end", off)
	// UsagePolicy is how far an account is run: PolicyPace starts extra hands (a subagent, a seat) only while there is room on pace, and
	// agents move off an account short of its weekly limit; PolicyFast starts them until an account's limit, and runs its week to the
	// limit before agents move off it, since what is left at its reset is lost. Neither holds an agent's own work.
	UsagePolicy = choice("usage_policy", PolicyPace, PolicyFast)
	// PaceAheadPts is how many points of the week an account may run ahead of its pace line under PolicyPace and still be ahead, not over
	// (read as a number): a person may lose a day of work, and what is spent early is drawn from later. Fast has no
	// weekly line.
	PaceAheadPts = Word{Key{Name: "pace_ahead_pts", Kind: Choice, Choices: []string{"0", "10", "20", "30"}, Default: DefaultPaceAheadPts}}
	// NetworkAddresses are the hosts the network listener serves (connection.addresses); unset serves -listen, and an empty list none.
	NetworkAddresses = Words{Key{Name: "network_addresses", Kind: List, Check: HostNames}}
	// KeepAwake is when the machine is kept from idle sleep: never, while the daemon runs, or while an agent is mid-turn.
	KeepAwake = choice("keep_awake", AwakeOff, AwakeOn, AwakeWorking)
	// Sharing is when a heavy run of the main machine's goes to a lent machine: whenever one is free, only while the main machine is
	// busy, or never.
	Sharing = Word{Key{Name: "sharing", Kind: Choice, Choices: []string{ShareAlways, ShareBusy, ShareNever}, Default: ShareBusy}}
	// ReadDeadline is how long a read of the daemon's board may run before it is cancelled and logged with its statement. A read that
	// runs for minutes keeps the WAL from being checkpointed, and every read then slows. Off by default.
	ReadDeadline = choice("read_deadline", ReadsNoDeadline, "10s", "30s", "1m", "5m")
	// DevMode: the daemon restarts itself when its own code changed.
	DevMode = flag("dev_mode", off)
	// RecentAsks: the lead's first task may read the first line of the person's recent asks to their own Claude Code and Codex, a consent
	// given on the Bring your setup card.
	RecentAsks = flag("recent_asks", on)
	// ProjectsFolder is the folder a new workspace's or a clone's folder is made in when none is given.
	ProjectsFolder = text("projects_folder", Folder, nil)

	// The phone notifications, one switch per notice kind, and whether one that is not silent by its kind plays a sound.
	PushAllow  = flag("push_allow", on)
	PushDecide = flag("push_decide", on)
	PushReview = flag("push_review", on)
	PushDone   = flag("push_done", on)
	PushByHand = flag("push_by_hand", on)
	PushSound  = flag("push_sound", on)
)
