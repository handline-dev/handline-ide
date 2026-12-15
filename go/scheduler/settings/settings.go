package settings

import (
	"os"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// CostAskTimesKey: when a task's spend first passes this many times its holder's usual task cost, the holder is asked once for one line on
// why. Global and per agent; 0, the default, asks nothing.
const CostAskTimesKey = "cost_ask_times"

// CostAskTimes is CostAskTimesKey: the agent's own, 0 included, then config.yaml's; 0 is off.
func (s *Settings) CostAskTimes(agent string) int64 {
	if n, ok := nonNegative(s.agentConfig(agent)[CostAskTimesKey]); ok {
		return n
	}
	n, _ := nonNegative(s.config()[CostAskTimesKey])
	return n
}

// CompactAtTaskEndKey: once the context passes the compact line, nothing more is typed into a running turn (it goes to the fresh
// session), and a task in progress closes before the compact runs. Global and per agent; off by default.
const CompactAtTaskEndKey = "compact_at_task_end"

// ClusterNameKey is the cluster's name, kept on the board (meta): two random words given at the first start without one, changed by
// the owner.
const ClusterNameKey = "cluster_name"

// Settings reads config.yaml's global values, and an agent's row's own over them.
type Settings struct {
	Home   string
	Roster *team.Roster
}

func nonNegative(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), n >= 0
	case int64:
		return n, n >= 0
	}
	return 0, false
}

// config is config.yaml as the readers see it; one that cannot be read is empty.
func (s *Settings) config() map[string]any {
	b, err := os.ReadFile(paths.ConfigFile(s.Home))
	if err != nil {
		return map[string]any{}
	}
	v, err := yamlcompat.Parse(string(b))
	if err != nil {
		return map[string]any{}
	}
	m, _ := v.(map[string]any)
	if m == nil {
		return map[string]any{}
	}
	return m
}

// agentConfig is the agent's own config, {} for one that cannot be read: closing must not stall on a bad agent row.
func (s *Settings) agentConfig(agent string) map[string]any {
	if s.Roster == nil {
		return map[string]any{}
	}
	cfg, err := s.Roster.Read(agent)
	if err != nil || cfg == nil {
		return map[string]any{}
	}
	return cfg
}

// Flag is a true/false setting from config.yaml, or def when it is absent or not one.
func (s *Settings) Flag(key string, def bool) bool {
	if b, ok := s.config()[key].(bool); ok {
		return b
	}
	return def
}

// AgentFlag is a true/false setting: the agent's own column wins, then config.yaml's, then def.
func (s *Settings) AgentFlag(agent, key string, def bool) bool {
	if b, ok := s.agentConfig(agent)[key].(bool); ok {
		return b
	}
	return s.Flag(key, def)
}
