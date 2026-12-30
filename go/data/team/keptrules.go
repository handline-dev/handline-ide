package team

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/sqltext"
)

// The kept rules (docs/design/people-workspaces.md "Workspace rules"): rows of workspace_settings, set by the owner. A workspace's own
// value beats the machine default (workspace 0), which beats the built-in: no rule.
const (
	RuleAccounts       = "accounts"
	RuleAgentCap       = "agent_cap"
	RuleToolsDeny      = "tools_deny"
	RuleModeMax        = "mode_max"
	RuleReviewRequired = "review_required"
	// RuleSummaryRequired refuses a finish handed to land_by that does not say what changes for the founder (summary, before, why, now).
	RuleSummaryRequired = "summary_required"
	// RuleFoldRequired refuses a handoff to land_by, and a push, in which a later commit of a task rewrites lines an earlier one added.
	RuleFoldRequired  = "fold_required"
	RuleLandBy        = "land_by"
	RuleLandCheck     = "land_check"
	// RuleHandoffCheck is the command hl runs, where the work was done, before it is handed to land_by: a failure keeps it there.
	RuleHandoffCheck = "handoff_check"
	// RuleScreenCheckBy is the agent a finish with screen work goes to for a design check before it is Ready for the founder: it passes the
	// finish on or sends it back to its maker. "" for no check.
	RuleScreenCheckBy = "screen_check_by"
	RuleOfficeArrange = "office_arrange"
	RuleOfficeHang    = "office_hang"
)

// OfficeArrangers is who office_arrange lets arrange the office besides the founder, fewest first.
var OfficeArrangers = []string{"lead", "team"}

// MachineRules is the workspace number of the machine default, and MachineName its name in a rules proposal.
const (
	MachineRules = 0
	MachineName  = "machine"
	FromMachine  = " (machine default)" // after a value a workspace follows
)

// ModeOrder is Modes from weakest to strongest, the order mode_max caps by.
var ModeOrder = []string{"plan", "default", "acceptEdits", "auto"}

// ruleOrder is the order rules are listed and rendered in.
var ruleOrder = []string{RuleAccounts, RuleAgentCap, RuleToolsDeny, RuleModeMax, RuleReviewRequired, RuleSummaryRequired, RuleFoldRequired, RuleLandBy,
	RuleLandCheck, RuleHandoffCheck, RuleScreenCheckBy, RuleOfficeArrange, RuleOfficeHang}

// atNextStart are the rules a running session keeps until its next start.
var atNextStart = []string{RuleToolsDeny, RuleModeMax}

// RuleAtNextStart is whether a running session keeps rule key until its next start; it is told of every other rule's change.
func RuleAtNextStart(key string) bool { return slices.Contains(atNextStart, key) }

// KeptRule is one rule in force for a workspace: its value (int64, []string, string or bool) and where it comes from.
type KeptRule struct {
	Key    string
	Value  any
	Source string // "workspace" or "machine"
	SetBy  string
	SetAt  int64
}

// Words is the rule as a refusal names it: its key, its value and who set it.
func (r KeptRule) Words() string {
	v := fmt.Sprint(r.Value)
	if list, ok := r.Value.([]string); ok {
		v = strings.Join(list, ", ")
	}
	return fmt.Sprintf("%s %s (set by %s)", r.Key, v, addr.Ref(r.SetBy))
}

// IsRuleKey is whether key names a kept rule.
func IsRuleKey(key string) bool { return slices.Contains(ruleOrder, key) }

// NotARule is why key names no kept rule.
func NotARule(key string) error {
	return fmt.Errorf("%s is not a kept rule (%s)", key, strings.Join(ruleOrder, ", "))
}

// ParseRule is v (as JSON decodes it) as key's value, or why it cannot be.
func ParseRule(key string, v any) (any, error) {
	switch {
	case !IsRuleKey(key):
		return nil, NotARule(key)
	case key == RuleAgentCap:
		n, ok := wholeNumber(v)
		if !ok || n < 0 {
			return nil, fmt.Errorf("%s is a whole number, 0 for no rule", key)
		}
		return n, nil
	case key == RuleAccounts || key == RuleToolsDeny:
		list, ok := v.([]any)
		if !ok {
			return nil, fmt.Errorf("%s is a list of names, empty for no rule", key)
		}
		out := []string{}
		for _, x := range list {
			s, ok := x.(string)
			if s = strings.TrimSpace(s); !ok || s == "" {
				return nil, fmt.Errorf("%s is a list of names, empty for no rule", key)
			}
			if key == RuleToolsDeny && strings.Contains(s, ",") {
				return nil, fmt.Errorf("%s names one tool each, with no comma: %s", key, s)
			}
			if !slices.Contains(out, s) {
				out = append(out, s)
			}
		}
		return out, nil
	case key == RuleLandBy || key == RuleLandCheck || key == RuleHandoffCheck || key == RuleScreenCheckBy:
		s, ok := v.(string)
		if !ok {
			return nil, fmt.Errorf("%s is text, empty for no rule", key)
		}
		return strings.TrimSpace(s), nil
	case key == RuleModeMax || key == RuleOfficeArrange:
		choices := ModeOrder
		if key == RuleOfficeArrange {
			choices = OfficeArrangers
		}
		s, ok := v.(string)
		if !ok || s != "" && !slices.Contains(choices, s) {
			return nil, fmt.Errorf("%s is one of %s, or empty for no rule", key, strings.Join(choices, ", "))
		}
		return s, nil
	default: // review_required, summary_required, fold_required, office_hang
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("%s is true or false", key)
		}
		return b, nil
	}
}

// RuleFromText is key's value written as text (RuleText's form), as JSON would decode it for ParseRule to judge.
func RuleFromText(key, text string) any {
	switch key {
	case RuleAgentCap:
		if n, err := strconv.ParseInt(text, 10, 64); err == nil {
			return n
		}
	case RuleReviewRequired, RuleSummaryRequired, RuleFoldRequired, RuleOfficeHang:
		switch text {
		case "true":
			return true
		case "false":
			return false
		}
	case RuleAccounts, RuleToolsDeny:
		var out []any
		for _, s := range strings.Split(text, ",") {
			out = append(out, s)
		}
		return out
	}
	return text
}

// RuleText is value (from ParseRule) as text, "" for nil.
func RuleText(value any) string {
	switch v := value.(type) {
	case nil:
		return ""
	case []string:
		return strings.Join(v, ", ")
	}
	return fmt.Sprint(value)
}

// wholeNumber is v as a whole number, however JSON was decoded.
func wholeNumber(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), n == float64(int64(n))
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

// RuleOn is whether value holds anything: 0, an empty list or name and false are no rule.
func RuleOn(value any) bool {
	switch v := value.(type) {
	case int64:
		return v != 0
	case []string:
		return len(v) > 0
	case string:
		return v != ""
	case bool:
		return v
	}
	return false
}

// SetRule keeps value (from ParseRule) as key's on workspace ws (MachineRules for the machine default), set by by at now.
func SetRule(q db.Q, ws int64, key string, value any, by string, now int64) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = q.Exec("INSERT INTO workspace_settings(workspace, key, value, set_by, set_at) VALUES(?, ?, ?, ?, ?) "+
		"ON CONFLICT(workspace, key) DO UPDATE SET value = excluded.value, set_by = excluded.set_by, set_at = excluded.set_at",
		ws, key, string(raw), by, now)
	return err
}

// ClearRule takes key off ws, which then follows the level below.
func ClearRule(q db.Q, ws int64, key string) error {
	_, err := q.Exec("DELETE FROM workspace_settings WHERE workspace = ? AND key = ?", ws, key)
	return err
}

// ClearWorkspace takes away what is kept for ws, which is gone: its rules, its office and its groups.
func ClearWorkspace(q db.Q, ws int64) error {
	for _, table := range []sqltext.SQL{"workspace_settings", "office_layouts", "office_changes", "agent_groups", "agent_group_changes"} {
		if _, err := q.Exec(string("DELETE FROM "+table+" WHERE workspace = ?"), ws); err != nil {
			return err
		}
	}
	return nil
}

// KeptRules is every rule set for ws or on the machine, ws's beating the machine's, in rule order. A value set to no rule is in it too:
// a workspace's 0 still beats the machine's 3.
func KeptRules(q db.Q, ws int64) ([]KeptRule, error) {
	rows, err := q.Query("SELECT workspace, key, value, set_by, set_at FROM workspace_settings WHERE workspace IN (?, ?) "+
		"ORDER BY workspace = ?", MachineRules, ws, ws)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byKey := map[string]KeptRule{}
	for rows.Next() {
		var at int64
		var r KeptRule
		var raw string
		if err := rows.Scan(&at, &r.Key, &raw, &r.SetBy, &r.SetAt); err != nil {
			return nil, err
		}
		var v any
		if json.Unmarshal([]byte(raw), &v) != nil {
			continue
		}
		if r.Value, err = ParseRule(r.Key, v); err != nil {
			continue // a key or value this build does not know
		}
		r.Source = "machine"
		if at != MachineRules {
			r.Source = "workspace"
		}
		byKey[r.Key] = r // the workspace's row comes last
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]KeptRule, 0, len(byKey))
	for _, r := range byKey {
		out = append(out, r)
	}
	slices.SortFunc(out, func(a, b KeptRule) int { return slices.Index(ruleOrder, a.Key) - slices.Index(ruleOrder, b.Key) })
	return out, nil
}

// WorkspaceID is the id of the workspace named name; ok is false for none.
func WorkspaceID(q db.Q, name string) (int64, bool, error) {
	var id int64
	err := q.QueryRow("SELECT id FROM workspaces WHERE name = ?", name).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, err == nil, err
}

// RulesBlock is the rules in force as the lines agents read under their team's text, "" with none on.
func RulesBlock(rules []KeptRule) string {
	var parts []string
	for _, r := range rules {
		if !RuleOn(r.Value) {
			continue
		}
		var v string
		switch x := r.Value.(type) {
		case []string:
			v = strings.Join(x, ", ")
		case bool:
			v = "on"
		default:
			v = fmt.Sprint(x)
		}
		line := r.Key + " " + v
		if slices.Contains(atNextStart, r.Key) {
			line += " (from the next session)"
		}
		parts = append(parts, line)
	}
	if len(parts) == 0 {
		return ""
	}
	return "Kept rules (set by the owner): " + strings.Join(parts, "; ") + "."
}

// KeptBlocks gives Rules each workspace's RulesBlock. A read that fails gives the last block read, so a failing read is no change to
// the rules agents are told.
type KeptBlocks struct {
	Q    db.Q
	mu   sync.Mutex
	last map[string]string
}

// Block is the RulesBlock of the workspace named name: "" for a team with no workspace row.
func (k *KeptBlocks) Block(name string) string {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.last == nil {
		k.last = map[string]string{}
	}
	id, ok, err := WorkspaceID(k.Q, name)
	var rules []KeptRule
	if err == nil && ok {
		rules, err = KeptRules(k.Q, id)
	}
	if err != nil {
		return k.last[name]
	}
	for i, r := range rules {
		if who, isText := r.Value.(string); isText && (r.Key == RuleLandBy || r.Key == RuleScreenCheckBy) {
			names := Landers(who)
			for j, n := range names {
				names[j] = addr.For(k.Q, "", n) // the agents read its names
			}
			rules[i].Value = strings.Join(names, ", ")
		}
	}
	k.last[name] = RulesBlock(rules)
	return k.last[name]
}

// Held is the two kept rules a session starts under: tools its agents may not use, and the strongest mode they may be given.
type Held struct {
	Deny      []string
	ModeMax   string // "" for no rule
	ModeSetBy string
	LandBy    string // the agents that push to a default branch, each its own repository, comma-separated; "" for no rule
}

// HeldFor is the tools_deny, mode_max and land_by in force for workspace ws.
func HeldFor(q db.Q, ws int64) (Held, error) {
	rules, err := KeptRules(q, ws)
	var h Held
	for _, r := range rules {
		switch v := r.Value.(type) {
		case []string:
			if r.Key == RuleToolsDeny {
				h.Deny = v
			}
		case string:
			switch r.Key {
			case RuleModeMax:
				h.ModeMax, h.ModeSetBy = v, r.SetBy
			case RuleLandBy:
				h.LandBy = v
			}
		}
	}
	return h, err
}

// ModeOver is whether mode is stronger than the cap.
func (h Held) ModeOver(mode string) bool {
	return h.ModeMax != "" && slices.Index(ModeOrder, mode) > slices.Index(ModeOrder, h.ModeMax)
}

// CapMode is mode, or the cap when mode is stronger.
func (h Held) CapMode(mode string) string {
	if h.ModeOver(mode) {
		return h.ModeMax
	}
	return mode
}

// ModeRefusal is why mode may not be given to an agent of the workspace: "" when it may.
func (h Held) ModeRefusal(mode string) string {
	if !h.ModeOver(mode) {
		return ""
	}
	return fmt.Sprintf("mode %s is stronger than mode_max %s, set by %s for its workspace", mode, h.ModeMax, h.ModeSetBy)
}

// AgentRules is KeptRules of the workspace agent (its key) is in, and that workspace's name.
func AgentRules(q db.Q, agent string) ([]KeptRule, string, error) {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return nil, "", nil
	}
	var ws int64
	var name string
	err := q.QueryRow("SELECT w.id, w.name FROM agents a JOIN workspaces w ON w.id = a.workspace WHERE a.id = ?", id).Scan(&ws, &name)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	} else if err != nil {
		return nil, "", err
	}
	rules, err := KeptRules(q, ws)
	return rules, name, err
}

// WorkspaceAgents is every agent (key) of the workspace agent is in, agent too.
func WorkspaceAgents(q db.Q, agent string) ([]string, error) {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return nil, nil
	}
	rows, err := q.Query("SELECT id FROM agents WHERE workspace = (SELECT workspace FROM agents WHERE id = ?)", id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var a int64
		if err := rows.Scan(&a); err != nil {
			return nil, err
		}
		out = append(out, actor.Key(actor.Agent, a))
	}
	return out, rows.Err()
}
