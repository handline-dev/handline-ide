package hold

import "time"

// The causes of a task's wait that are no hold on a start.
const (
	// AccountsOverPace: no temp can start, as every account it may run on is over its pace.
	AccountsOverPace Kind = "accounts_over_pace"
	// BehindTask: it waits for the task its agent works on.
	BehindTask Kind = "behind_task"
)

// Cause is the specific condition a task waits on, as the apps read it (the contract's TaskWaitCause), kept beside the words.
type Cause struct {
	Kind    Kind   `json:"kind"`
	Device  string `json:"device,omitempty"`
	Account string `json:"account,omitempty"`
	Until   string `json:"until,omitempty"`
	Since   string `json:"since,omitempty"`
	Task    int64  `json:"task,omitempty"`
}

// WaitCause is r as a task's cause, nil for a reason the apps know only by its words.
func (r Reason) WaitCause() *Cause {
	switch r.Kind {
	case CPULimit:
		return &Cause{Kind: r.Kind, Device: r.Device}
	case DevicesBusy:
		return &Cause{Kind: r.Kind}
	case DeviceOffline:
		return &Cause{Kind: r.Kind, Device: r.Device, Since: stamp(r.Since)}
	case UsageWall:
		return &Cause{Kind: r.Kind, Account: r.Account, Until: stamp(r.Until)}
	}
	return nil
}

// stamp is unix seconds as the contract's Timestamp, "" for none known.
func stamp(at int64) string {
	if at == 0 {
		return ""
	}
	return time.Unix(at, 0).UTC().Format(time.RFC3339)
}
