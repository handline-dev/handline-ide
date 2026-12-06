package proposalwrites

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/protocol/rpc"
)

// answered is prop as an approved apply runs it: each retire step carries the founder's recorded answer for a worktree that holds work,
// and save where they gave none, so the work is kept unless they said force. A worktree value in the draft, which agents can write, is
// never read.
func (e *Env) answered(prop *Prop) *Prop {
	var said map[string]any
	if got := e.decisionOf(prop.id()); got != nil {
		said, _ = got["worktrees"].(map[string]any)
	}
	pick := func(agent string) string {
		if said[agent] == worktreeprune.Force {
			return worktreeprune.Force
		}
		return worktreeprune.Save
	}
	out := prop.clone()
	switch prop.kind() {
	case "retire":
		out.set("worktree", pick(prop.str("agent")))
	case bundle:
		for _, x := range prop.pairs {
			if m := itemKey.FindStringSubmatch(x.Key); m != nil && m[2] == "kind" && x.Val == "retire" {
				out.set("i"+m[1]+".worktree", pick(prop.str("i"+m[1]+".agent")))
			}
		}
	}
	return out
}

// worktreeAnswers is proposal.decide's worktrees: save or force for the agent of a retire step of prop, keyed as the step names it.
func worktreeAnswers(prop *Prop, v any) (map[string]string, error) {
	if v == nil {
		return nil, nil
	}
	given, ok := v.(map[string]any)
	if !ok {
		return nil, rpc.BadRequestError("worktrees maps a retire step's agent to save or force", "worktrees", rpc.InvalidParams)
	}
	out := map[string]string{}
	for agent, answer := range given {
		if answer != worktreeprune.Save && answer != worktreeprune.Force {
			return nil, rpc.BadRequestError(fmt.Sprintf("worktrees.%s is save or force, not %v", agent, answer), "worktrees", rpc.InvalidParams)
		}
		if !slices.ContainsFunc(stepsOf(prop), func(it *Prop) bool { return it.kind() == "retire" && it.str("agent") == agent }) {
			return nil, rpc.BadRequestError(fmt.Sprintf("worktrees names %s, which no retire step of proposal %s does", agent, prop.id()), "worktrees", rpc.InvalidParams)
		}
		out[agent] = answer.(string)
	}
	return out, nil
}
