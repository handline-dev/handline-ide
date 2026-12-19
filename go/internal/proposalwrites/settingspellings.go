package proposalwrites

import (
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
)

// `hl propose rules` and `hl propose sandbox` are spellings of a settings proposal: each drafts kind settings, checked and applied as
// any other.

// rulesAsSettings are `hl propose rules`'s args as a settings proposal's: a workspace's rules at its scope, the machine default's at the
// cluster's. An empty value puts the rule back to what the wider scope gives (a reset), as workspace.rule.set's empty value clears it.
func (e *Env) rulesAsSettings(args map[string]any) (map[string]any, string, error) {
	name := argStr(args, "name")
	if k, err := paths.WorkspaceKeyIn(e.DB, team.MachineName); err != nil {
		return nil, "", err
	} else if k != "" && name == team.MachineName {
		return nil, "a workspace is named machine: name it by its key, " + k, nil
	}
	raw, _ := args["sets"].(map[string]any)
	if len(raw) == 0 {
		return nil, "name the rules to change, key to value", nil
	}
	sets, resets := map[string]any{}, []any{}
	for k, v := range raw {
		text, isText := v.(string)
		if !isText {
			return nil, k + " is text, as `hl propose rules` writes it", nil
		}
		if why := textShown(k, text); why != "" {
			return nil, why, nil
		}
		if d, ok := settingsreg.Lookup(k); !ok || d.Store() != "rule" {
			return nil, k + " is not a kept rule: hl propose settings asks for any other setting", nil
		}
		if strings.TrimSpace(text) == "" {
			resets = append(resets, k)
		} else {
			sets[k] = text
		}
	}
	out := map[string]any{"sets": sets, "resets": resets}
	if name != team.MachineName {
		out[settingsreg.Workspace] = name
	}
	return out, "", nil
}

// sandboxAsSettings are `hl propose sandbox`'s args, one entry of the asking agent's sandbox_allow, as a settings proposal's: the entry
// its Allow adds to the list as it is then, keeping every other, at the asking agent, or for a temp or a person's seat at the agent it is a
// seat of, whose settings it reads. The list itself is never in the proposal: its lines are not one line of a draft.
func (e *Env) sandboxAsSettings(by string, args map[string]any) (map[string]any, *team.SandboxEntry, string, error) {
	key := paths.WhoKey(e.Home, by)
	if key == "" || e.agentOf(by, argStr(args, "name"), nil) != key {
		return nil, nil, "an agent asks for its own sandbox only", nil
	}
	raw, _ := args["sets"].(map[string]any)
	sets := map[string]string{}
	for k, v := range raw {
		sets[k], _ = v.(string)
	}
	target := key
	if from, err := paths.SeatOf(e.DB, key); err != nil {
		return nil, nil, "", err
	} else if from != "" {
		target = from
	}
	if why := e.sandboxAskProblem(target, sets); why != "" {
		return nil, nil, why, nil
	}
	return map[string]any{settingsreg.Agent: target}, &team.SandboxEntry{Kind: sets["kind"], Value: sets["value"]}, "", nil
}

// withEntry is the sandbox_allow list text with entry added on the day of the Allow, and whether it was not there yet.
func withEntry(list any, entry team.SandboxEntry) (string, bool) {
	text, _ := list.(string)
	return team.WithSandboxEntry(text, entry.Kind, entry.Value, time.Now())
}
