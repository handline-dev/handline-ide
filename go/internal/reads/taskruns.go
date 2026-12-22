package reads

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

// proposalCache shares parsed proposals and their task index across the read Envs for a home.
var proposalCache sync.Map // home -> *proposalCacheEntry

type proposalCacheEntry struct {
	mu       sync.Mutex
	sig      string
	snapshot *proposalSnapshot
}

type proposalSnapshot struct {
	all    []proposal
	byTask map[int64][]proposal
}

// ProposalSignature is whether the store changed: each proposal file by name, inode, size and modification time. A write renames a
// new file in, so its inode moves even within one clock tick.
func ProposalSignature(home string) string {
	files, _ := filepath.Glob(filepath.Join(home, "proposals", "*.yaml"))
	slices.Sort(files)
	var b strings.Builder
	for _, f := range files {
		st, err := os.Stat(f)
		if err != nil {
			continue
		}
		var ino uint64
		if s, ok := st.Sys().(*syscall.Stat_t); ok {
			ino = s.Ino
		}
		fmt.Fprintf(&b, "%s=%d,%d,%d;", filepath.Base(f), ino, st.Size(), st.ModTime().UnixNano())
	}
	return b.String()
}

func (e *Env) proposalSnapshot() *proposalSnapshot {
	if e.once == nil {
		return e.currentProposalSnapshot()
	}
	if e.once.proposals == nil {
		e.once.proposals = e.currentProposalSnapshot()
	}
	return e.once.proposals
}

func (e *Env) currentProposalSnapshot() *proposalSnapshot {
	value, _ := proposalCache.LoadOrStore(e.Home, &proposalCacheEntry{})
	entry := value.(*proposalCacheEntry)
	entry.mu.Lock()
	defer entry.mu.Unlock()
	sig := ProposalSignature(e.Home)
	if entry.snapshot != nil && entry.sig == sig {
		return entry.snapshot
	}
	all, complete := e.readProposals()
	snapshot := &proposalSnapshot{all: all, byTask: map[int64][]proposal{}}
	for _, proposal := range all {
		if task, _ := proposal.get("task").(int64); task > 0 && proposal.text("kind") == "run" {
			snapshot.byTask[task] = append(snapshot.byTask[task], proposal)
		}
	}
	if complete {
		entry.sig, entry.snapshot = sig, snapshot
	}
	return snapshot
}

// cloneProposals gives readers their own order and flat fields. Flat values are scalars.
func cloneProposals(proposals []proposal) []proposal {
	out := slices.Clone(proposals)
	for index := range out {
		out[index].keys = slices.Clone(out[index].keys)
		out[index].m = maps.Clone(out[index].m)
	}
	return out
}

func (e *Env) proposals() []proposal {
	return cloneProposals(e.proposalSnapshot().all)
}

func (e *Env) visibleProposals() []proposal {
	person := e.person()
	return slices.DeleteFunc(e.proposals(), func(p proposal) bool {
		return p.text("kind") == rulesfold.ReviewKind && p.text("agent") != person
	})
}

func (e *Env) proposalsForCaller(c *rpc.Conn) []proposal {
	if c != nil && !actor.IsPerson(c.Caller.Key) {
		return slices.DeleteFunc(e.proposals(), func(p proposal) bool { return p.text("kind") == rulesfold.ReviewKind })
	}
	return e.visibleProposals()
}

// taskRuns is the run proposals asked while their agent was doing task tid.
func (e *Env) taskRuns(tid int64) []proposal {
	return cloneProposals(e.proposalSnapshot().byTask[tid])
}
