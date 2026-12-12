package proposalwrites

import (
	"slices"
	"strings"
	"unicode"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// A rules proposal is an agent's ask for kept rules of a workspace, or of the machine default (`hl propose rules`): the founder's OK
// sets each pair as workspace.rule.set would, by the founder, all or none. Its agent field is the workspace's key, or team.MachineName.

// ruleOf is text as a rule's value for ruleValue, nil (clear it) for empty text.
func ruleOf(key, text string) any {
	if text = strings.TrimSpace(text); text == "" {
		return nil
	}
	return team.RuleFromText(key, text)
}

// draftRules is the rules proposal args ask for, or why there is none.
func (e *Env) draftRules(by string, args map[string]any, why string) (*Prop, string, error) {
	if why = strings.TrimSpace(why); why == "" {
		return nil, "say why: the founder is being asked to decide, not to rubber-stamp", nil
	}
	ws, about := int64(team.MachineRules), team.MachineName
	name := argStr(args, "name")
	if k, err := paths.WorkspaceKeyIn(e.DB, team.MachineName); err != nil {
		return nil, "", err
	} else if k != "" && name == team.MachineName {
		return nil, "a workspace is named machine: name it by its key, " + k, nil
	}
	if name != team.MachineName {
		w, err := e.workspaceOf(map[string]any{"workspace": name})
		if err != nil {
			return nil, "", err // "no workspace <name>", as workspace.rule.set says it
		}
		ws, about = w.id, w.key
	}
	raw, _ := args["sets"].(map[string]any)
	if len(raw) == 0 {
		return nil, "name the rules to change, key to value", nil
	}
	prop, err := newProp("rules", about, by, why)
	if err != nil {
		return nil, "", err
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		text, isText := raw[k].(string)
		if !isText {
			return nil, k + " is text, as `hl propose rules` writes it", nil
		}
		if why := textShown(k, text); why != "" {
			return nil, why, nil
		}
		value, _, why, err := e.ruleValue(e.DB, ws, k, ruleOf(k, text))
		if err != nil || why != "" {
			return nil, why, err
		}
		c, err := ruleChange(e.DB, ws, k, value)
		if err != nil {
			return nil, "", err
		}
		if c.same {
			continue
		}
		prop.set("set."+k, c.set)
		prop.set("was."+k, c.was)
		prop.set("then."+k, c.then)
	}
	if len(prop.sets()) == 0 {
		return nil, team.Nothing + ": it is already so", nil
	}
	return prop, "", nil
}

// textShown is why text would not read on the card as what is kept, or "".
func textShown(key, text string) string {
	if strings.Contains(text, "<@") || strings.ContainsFunc(text, func(r rune) bool { return !unicode.IsPrint(r) }) {
		return key + " carries a character the card cannot show as it is (a control, a line break, an invisible one, or <@)"
	}
	return ""
}

// change is one pair of a rules proposal: the text to set ("" clears), and what is in force before and after as the card shows it.
type change struct {
	set, was, then string
	same           bool
}

func ruleChange(q db.Q, ws int64, key string, value any) (change, error) {
	rules, err := team.KeptRules(q, ws)
	if err != nil {
		return change{}, err
	}
	machine, err := team.KeptRules(q, team.MachineRules)
	if err != nil {
		return change{}, err
	}
	own, byMachine := "", ""
	has := false
	for _, r := range rules {
		if r.Key == key && (r.Source == "workspace" || ws == team.MachineRules) {
			own, has = team.RuleText(r.Value), true
		}
	}
	for _, r := range machine {
		if r.Key == key && ws != team.MachineRules && team.RuleOn(r.Value) {
			byMachine = team.RuleText(r.Value) + team.FromMachine
		}
	}
	c := change{set: team.RuleText(value), was: byMachine, then: byMachine, same: has == (value != nil)}
	if has {
		c.was = textsafe.Oneline(own)
	}
	if value != nil {
		c.then = c.set
	}
	c.same = c.same && own == c.set
	return c, nil
}

// doRules sets exactly the rules that were proposed.
func (e *Env) doRules(p step) (bool, string, error) {
	ws, where := int64(team.MachineRules), "the machine default"
	if about := p.str("agent"); about != team.MachineName {
		k, id, ok := actor.Parse(about)
		if !ok || k != actor.Workspace {
			return false, about + " is not a workspace", nil
		}
		if there, err := workspaceThere(p.tx, id); err != nil {
			return false, "", err
		} else if !there {
			return false, "its workspace is gone", nil
		}
		ws, where = id, addr.Ref(about)
	}
	var said []string
	for _, kv := range p.setPairs() {
		value, _, why, err := e.ruleValue(p.tx, ws, kv[0], ruleOf(kv[0], kv[1]))
		if err != nil || why != "" {
			return false, why, err
		}
		// The draft is a file any agent may write: what is set is what the card showed, and the card is true now.
		c, err := ruleChange(p.tx, ws, kv[0], value)
		if err != nil {
			return false, "", err
		}
		raw, isText := p.get("set." + kv[0]).(string)
		if !isText || textShown(kv[0], raw) != "" || raw != c.set || p.str("was."+kv[0]) != c.was || p.str("then."+kv[0]) != c.then {
			return false, kv[0] + " is not now as the proposal shows it: raise it again", nil
		}
		approver, err := actor.Owner(p.tx)
		if err != nil {
			return false, "", err
		}
		if err := putRule(p.tx, ws, kv[0], value, approver); err != nil {
			return false, "", err
		}
		done := " set"
		if value == nil {
			done = " cleared"
		}
		said = append(said, kv[0]+done)
	}
	return true, where + ": " + strings.Join(said, ", "), nil
}
