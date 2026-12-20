package config

// What a new agent runs on when nothing sets it, and the efforts there are, least first.
const (
	BuiltinModel  = "sonnet"
	BuiltinEffort = "medium"
)

var Efforts = []string{"low", "medium", "high", "xhigh", "max"}

// The values of the choice settings.
const (
	SplitAuto   = "auto"
	SplitManual = "manual"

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
	// AccountSplit is how agents are spread over accounts: SplitAuto places and moves them; SplitManual never does, and an agent stays on
	// the account it is on and waits at its wall (a person's move still goes). Global and per agent.
	AccountSplit = choice("account_split", SplitAuto, SplitManual)
	// UsagePolicy is how far an account is run: PolicyPace starts extra hands (a subagent, a seat) only while there is room on pace, and
	// agents move off an account short of its weekly limit; PolicyFast starts them until an account's limit, and runs its week to the
	// limit before agents move off it, since what is left at its reset is lost. Neither holds an agent's own work.
	UsagePolicy = choice("usage_policy", PolicyPace, PolicyFast)
	// NetworkAddresses are the hosts the network listener serves (connection.addresses); unset serves -listen, and an empty list none.
	NetworkAddresses = Words{Key{Name: "network_addresses", Kind: List, Check: HostNames}}
	// KeepAwake is when the machine is kept from idle sleep: never, while the daemon runs, or while an agent is mid-turn.
	KeepAwake = choice("keep_awake", AwakeOff, AwakeOn, AwakeWorking)
	// Sharing is when a heavy run of the main machine's goes to a lent machine: whenever one is free, only while the main machine is
	// busy, or never.
	Sharing = Word{Key{Name: "sharing", Kind: Choice, Choices: []string{ShareAlways, ShareBusy, ShareNever}, Default: ShareBusy}}
	// DevMode: the daemon restarts itself when its own code changed.
	DevMode = flag("dev_mode", off)
	// UpdateWithMain: the other Macs of the main's person install the main's release once no agent turn runs there, windows open or
	// not; off, once no window is open there either. Another person's Mac waits for no open window either way.
	UpdateWithMain = flag("update_with_main", off)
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
