package team

// SubagentModelKey is the model an agent's subagents run on: config.yaml's for every agent, an agent's own column over it. SubagentInherit,
// the default, leaves each subagent on the model its CLI picks (the agent's own, unless the subagent names one).
const (
	SubagentModelKey = "subagent_model"
	SubagentInherit  = "inherit"
)

// ValidSubagentModel is whether s is a value subagent_model takes: inherit or a model name; never default, an agent's word for following
// the global one.
func ValidSubagentModel(s string) bool {
	return s == SubagentInherit || (s != FollowGlobal && ValidModelName(s))
}

// SubagentModelFor is the model a launch hands the subagents for the setting v in force (the agent's own, else the global), "" for
// inherit or none.
func SubagentModelFor(v string) string {
	if v == SubagentInherit || !ValidModelName(v) {
		return ""
	}
	return v
}
