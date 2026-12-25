package access

import (
	"encoding/json"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// A sandbox allowance is one entry an agent asked for beyond its sandbox (`hl propose sandbox`), as a person answered it: Allow once, or
// Always allow. An entry is a kind (host, command, write or cert) and its value, as team.SandboxEntry has them.

// SandboxEntry is one allowance. At is when the person answered.
type SandboxEntry struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
	At    int64  `json:"at"`
	// After is the agent's last session start when a once entry was kept: the first fresh session started after it takes the entry, and
	// it is gone once a second has started. Unused for an always entry.
	After int64 `json:"after,omitempty"`
}

// sandboxAlwaysNS is where the always list is kept, a workspace's own entry: the protected store, which no agent can write, so an entry
// there is one a person pressed Always allow for.
const sandboxAlwaysNS = "sandbox-always"

var sandboxMu sync.Mutex

func sandboxOnceKey(agent string) string { return "sandbox_once:" + agent }

// WorkspaceOf is the key of the workspace the agent is in; "" for none.
func WorkspaceOf(q db.Q, agent string) (string, error) {
	name, _, err := paths.AgentNamed(q, agent)
	if err != nil || name == "" {
		return "", err
	}
	return paths.WorkspaceKeyIn(q, name)
}

// SandboxAlways is the workspace's always list, newest first; every agent of the workspace starts with it.
func SandboxAlways(home, workspace string) ([]SandboxEntry, error) {
	return readList[SandboxEntry](home, sandboxAlwaysNS, workspace)
}

func saveSandboxAlways(home, workspace string, es []SandboxEntry) error {
	return writeList(home, sandboxAlwaysNS, workspace, es, func(e SandboxEntry) int64 { return e.At })
}

// AddSandboxAlways keeps the entry on the workspace's list, once. Only a person's answer calls it.
func AddSandboxAlways(home, workspace, kind, value string, now time.Time) (added bool, err error) {
	sandboxMu.Lock()
	defer sandboxMu.Unlock()
	es, err := SandboxAlways(home, workspace)
	if err != nil {
		return false, err
	}
	if slices.ContainsFunc(es, func(e SandboxEntry) bool { return e.Kind == kind && e.Value == value }) {
		return false, nil
	}
	return true, saveSandboxAlways(home, workspace, append(es, SandboxEntry{Kind: kind, Value: value, At: now.Unix()}))
}

// RemoveSandboxAlways takes the entry off the list, and says whether it was there. A session that started with it keeps it until its
// next fresh start.
func RemoveSandboxAlways(home, workspace, kind, value string) (bool, error) {
	sandboxMu.Lock()
	defer sandboxMu.Unlock()
	es, err := SandboxAlways(home, workspace)
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(es), func(e SandboxEntry) bool { return e.Kind == kind && e.Value == value })
	if len(kept) == len(es) {
		return false, nil
	}
	return true, saveSandboxAlways(home, workspace, kept)
}

func storedOnce(q db.Q, agent string) ([]SandboxEntry, error) {
	v, ok, err := db.Meta(q, sandboxOnceKey(agent))
	if err != nil || !ok || v == "" {
		return nil, err
	}
	var es []SandboxEntry
	return es, json.Unmarshal([]byte(v), &es)
}

// PutSandboxOnce keeps the entry for the agent's next fresh session, and the resumes of it: a second fresh start drops it. A used-up
// entry is dropped too. q is the write's transaction.
func PutSandboxOnce(q db.Q, agent, kind, value string, now time.Time) error {
	es, err := storedOnce(q, agent)
	if err != nil {
		return err
	}
	live := es[:0:0]
	for _, e := range es {
		if n, err := fresh(q, agent, e.After); err != nil {
			return err
		} else if n < 2 && (e.Kind != kind || e.Value != value) {
			live = append(live, e)
		}
	}
	after, err := lastFresh(q, agent)
	if err != nil {
		return err
	}
	e := SandboxEntry{Kind: kind, Value: value, At: now.Unix(), After: after}
	b, err := json.Marshal(append(live, e))
	if err != nil {
		return err
	}
	return db.SetMeta(q, sandboxOnceKey(agent), string(b))
}

// SandboxOnceForLaunch is the once entries a session of the agent starts with, read before its start is recorded: a fresh session takes
// one no session has started after yet, a resumed one is the session that took it.
func SandboxOnceForLaunch(q db.Q, agent string, resuming bool) ([]SandboxEntry, error) {
	es, err := storedOnce(q, agent)
	if err != nil {
		return nil, err
	}
	var out []SandboxEntry
	for _, e := range es {
		n, err := fresh(q, agent, e.After)
		if err != nil {
			return nil, err
		}
		if (resuming && n < 2) || (!resuming && n == 0) {
			out = append(out, e)
		}
	}
	return out, nil
}
