package runner

// Wire is what this build speaks on the link between a master and its runners: the node.* and runner.* calls, the Beat and the shapes
// a launch sends. A change a new master needs of a runner (a new runner.* call, a field it relies on) raises it, and the master's caller
// checks the runner's (Registry.WireWhy) and refuses plainly; a change an older peer cannot follow (a call removed or renamed, a meaning
// changed, a field now required) raises MinWire to it too.
// 6 was a runner stamping its work reports with a task start's token, which nothing reads; Wire never goes down.
const Wire = 8

// MinWire is the oldest peer Wire this build still serves.
const MinWire = 2

// WireForeignLogin is the Wire from which a runner knows a login's foreign flag (an account not its person's takes no folder of its own).
const WireForeignLogin = 1

// WireLoginRecovery is the first wire that reports when a session's login fails and recovers.
const WireLoginRecovery = 2

// WireStoppedWork is the first Wire whose runner.work.pull serves a stopped session's folder, kept until runner.work.release.
const WireStoppedWork = 3

// WireExactWork is the first Wire that serves the reported commit instead of a session's current HEAD.
const WireExactWork = 4

// WireEdits is the first wire that carries an optional snapshot of uncommitted work.
const WireEdits = 5

// WireCLIInstall is the first wire that can install a vendor CLI on the runner.
const WireCLIInstall = 7

// WireGitHubConnections is the first wire that carries login identities and fenced drops.
const WireGitHubConnections = 8

// Compatible is whether a build speaking wire, serving peers from min, and one of this build work together: each one's Wire is at least
// the other's MinWire. A build too old to say its Wire says 0, and is not.
func Compatible(wire, min int) bool { return meet(Wire, MinWire, wire, min) }

func meet(aWire, aMin, bWire, bMin int) bool { return aWire >= bMin && bWire >= aMin }
