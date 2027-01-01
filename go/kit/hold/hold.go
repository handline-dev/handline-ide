// Package hold is the one shape of a wait. A start, a wake or a delivery that cannot go now is held by reasons, each a typed condition with
// the thing to fix (a device, an account, a time, a blocking task); a source reads the current state each tick and lists them, so nothing
// is remembered of a wait: when the list is empty the normal start runs, as if it had never waited.
package hold

import (
	"slices"
	"strings"

	"github.com/handline/handline/go/kit/timefmt"
)

// Kind is what holds.
type Kind string

// The kinds, in the order a list shows them: the first one a person can clear is the one a view says.
const (
	// Paused: the founder's pause holds new work (Until, 0 for until a resume).
	Paused Kind = "paused"
	// WorkspaceMoving: the agent's workspace is moving to another device.
	WorkspaceMoving Kind = "workspace_moving"
	// DeviceOffline: its device is down or not linked.
	DeviceOffline Kind = "device_offline"
	// DeviceUnfit: its device cannot run the agent (its Handline version, a tool not installed there).
	DeviceUnfit Kind = "device_unfit"
	// ToolMissing: the agent's tool (Vendor) is not installed on its device.
	ToolMissing Kind = "tool_missing"
	// NotLoggedIn: no account of the agent's vendor is logged in on its device (Vendor), or each one is refused or cannot start it.
	NotLoggedIn Kind = "not_logged_in"
	// NoAccount: logged in there, but on no account the agent may start on now (paused, another person's, its workspace's rule).
	NoAccount Kind = "no_account"
	// CPULimit: its device is busy, at its CPU limit or under memory pressure; a person's force start passes this one.
	CPULimit Kind = "cpu_limit"
	// DevicesBusy: every device that would take the task is busy, as CPULimit says it; a person's force start passes this one.
	DevicesBusy Kind = "devices_busy"
	// DevicesStandby: no other device can take the person's tasks.
	DevicesStandby Kind = "devices_standby"
	// DevicesClosed: no device is open to the person the task runs for.
	DevicesClosed Kind = "devices_closed"
	// UsageWall: the account its wake would land on is at a usage window (Account, Until, when the window rolls over).
	UsageWall Kind = "usage_wall"
	// SlotFull: no usage wall, but nothing may start: the account is paused or the workspace is at its agent cap.
	SlotFull Kind = "slot_full"
	// BlockedBy: the agent's current task waits on other tasks (Blockers).
	BlockedBy Kind = "blocked_by"
)

// HeldPrefix starts the words of every reason that holds a start, so a refusal that crossed a launch's plain-text answer is told from a
// failure (Waiting).
const HeldPrefix = "Waiting: "

const (
	pausedText = HeldPrefix + "new work is paused"
	deviceEnd  = " It starts when its machine can take it."
	busyEnd    = " It starts by itself when it calms down."
	accountEnd = " It starts when an account can take it."
)

// Reason is one condition that holds. The zero Reason is none.
type Reason struct {
	Kind    Kind
	Standby *Standby
	// Device is the node id of the device at fault, Name its name; Cause is what is wrong with it as a clause to follow its name
	// ("it is offline"), or the whole words when the kind has no device.
	Device, Name, Cause string
	// Version is the direction of an incompatible device version, if known.
	Version VersionDirection
	// Account and Vendor are the account walled, or the vendor nothing is logged in for.
	Account, Vendor string
	// OldTool and UpdatingTool identify a CLI hold without parsing its words.
	OldTool, UpdatingTool bool
	CanUpdate             *bool
	// Until is when the hold ends by itself, unix seconds; 0 for none known.
	Until int64
	// Since is when an offline device went, unix seconds; 0 for none known.
	Since int64
	// Blockers are the tasks a BlockedBy waits on.
	Blockers []int64
}

// Standby identifies a device that could take the work if its setting changed.
type Standby struct {
	Device string  `json:"device"`
	Others string  `json:"others"`
	Other  *string `json:"other"`
	Task   int64   `json:"task"`
}

type VersionDirection string

const (
	VersionOlder VersionDirection = "older"
	VersionNewer VersionDirection = "newer"
)

// None is whether r holds nothing.
func (r Reason) None() bool { return r.Kind == "" }

// Clause is what is wrong, said of the device by name: "Mac mini is offline", "MacBook Air: codex not installed".
func (r Reason) Clause() string {
	if r.Name == "" {
		return strings.TrimRight(r.Cause, ".")
	}
	rest, ok := strings.CutPrefix(r.Cause, "it ")
	if !ok {
		return r.Name + ": " + strings.TrimRight(r.Cause, ".")
	}
	return r.Name + " " + strings.TrimRight(rest, ".")
}

// Text is the reason in the words an agent's status and a refusal show, ending with the step that clears it.
func (r Reason) Text() string {
	switch r.Kind {
	case "":
		return ""
	case Paused:
		if r.Until == 0 {
			return pausedText + ". It starts when new work is resumed."
		}
		return pausedText + " until " + timefmt.Stamp(r.Until, timefmt.Clock) + ". It starts by itself then, or when new work is resumed."
	case CPULimit, DevicesBusy:
		return HeldPrefix + r.Clause() + "." + busyEnd
	case NotLoggedIn, NoAccount:
		return HeldPrefix + r.Clause() + "." + accountEnd
	case UsageWall, SlotFull, BlockedBy:
		return r.Cause
	}
	return HeldPrefix + r.Clause() + "." + deviceEnd
}

// String is Text, so a reason prints as its words.
func (r Reason) String() string { return r.Text() }

// Starts is whether the reason holds the start of a session; BlockedBy holds a task, which a session at its prompt waits on.
func (r Reason) Starts() bool { return !r.None() && r.Kind != BlockedBy }

// OnMachine is whether r is a condition of the device the session would open on: it is moving, offline, unfit, or has no login or no account to start on.
func (r Reason) OnMachine() bool {
	switch r.Kind {
	case WorkspaceMoving, DeviceOffline, DeviceUnfit, ToolMissing, NotLoggedIn, NoAccount, DevicesStandby, DevicesClosed:
		return true
	}
	return false
}

// HoldsAll is whether the reason holds even a person's message and a force start: nothing could run it. The pause and the CPU limit are
// what a person passes, and a wall or a blocking task is no condition of a start.
func (r Reason) HoldsAll() bool { return r.OnMachine() }

// IsPause is whether r is the founder's pause.
func (r Reason) IsPause() bool { return r.Kind == Paused }

// IsBusy is whether r is a busy wait, of one device or of every one that would take the task.
func (r Reason) IsBusy() bool { return r.Kind == CPULimit || r.Kind == DevicesBusy }

// List is every reason that holds an agent now, in the order of the kinds above.
type List []Reason

// First is the reason a view says: the first of the list, the zero Reason when none holds.
func (l List) First() Reason {
	if len(l) == 0 {
		return Reason{}
	}
	return l[0]
}

// Text is the words of the first reason, "" for none.
func (l List) Text() string { return l.First().Text() }

// String is Text, so a list prints as its first reason's words.
func (l List) String() string { return l.Text() }

// HoldsAll is whether any reason holds even a person's message and a force start.
func (l List) HoldsAll() bool {
	return slices.ContainsFunc(l, func(r Reason) bool { return r.HoldsAll() })
}

// Machine is the first reason of the device the session would open on, none when the list has none.
func (l List) Machine() Reason {
	for _, r := range l {
		if r.OnMachine() {
			return r
		}
	}
	return Reason{}
}

// Without is the list with every reason of the kinds left out.
func (l List) Without(kinds ...Kind) List {
	return slices.DeleteFunc(slices.Clone(l), func(r Reason) bool { return slices.Contains(kinds, r.Kind) })
}

// Has is whether a reason of kind holds.
func (l List) Has(kind Kind) bool {
	return slices.ContainsFunc(l, func(r Reason) bool { return r.Kind == kind })
}

// Source reads one family of reasons from current state for agent, none when it holds nothing. Every source is asked each time: a
// source keeps no flag of a wait it saw.
type Source func(agent string) List

// Waiting is whether a launch's plain-text answer says its start waits (a Reason's Text that waits), not that it failed: the words cross
// the terminal host, which answers a string.
func Waiting(why string) bool {
	if !strings.HasPrefix(why, HeldPrefix) {
		return false
	}
	return strings.HasSuffix(why, deviceEnd) || strings.HasSuffix(why, accountEnd) || strings.HasSuffix(why, busyEnd)
}

// WaitingOnDevice is whether a launch's answer says nothing could run it: Waiting that no person's message passes.
func WaitingOnDevice(why string) bool {
	return Waiting(why) && !strings.HasSuffix(why, busyEnd)
}

// IsWaitText is whether why is any hold's words (the pause's too), told from a failure.
func IsWaitText(why string) bool { return strings.HasPrefix(why, HeldPrefix) }

// BusyCause is the device's own words in a busy reason's text ("Mac mini is at its CPU limit"), "" for any other text.
func BusyCause(why string) string {
	if !strings.HasPrefix(why, HeldPrefix) || !strings.HasSuffix(why, busyEnd) {
		return ""
	}
	return strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(why, HeldPrefix), busyEnd), ".")
}
