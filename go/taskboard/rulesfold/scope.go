package rulesfold

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

func ruleAgents(q db.Q, person string) ([]lessons.RuleAgent, error) {
	agents, err := lessons.OwnedRuleAgents(q, person)
	if err != nil {
		return nil, err
	}
	scoped := make([]lessons.RuleAgent, 0, len(agents))
	for _, agent := range agents {
		learns, err := paths.LearnsAs(q, agent.Key)
		if err != nil {
			return nil, err
		}
		if learns != agent.Key {
			continue
		}
		agent.Role, err = team.AgentInstruction(q, agent.Key, db.PartRole)
		if err != nil {
			return nil, err
		}
		scoped = append(scoped, agent)
	}
	return scoped, nil
}

func validateScopes(rules []outRule, agents []lessons.RuleAgent) error {
	valid := make(map[string]bool, len(agents))
	for _, agent := range agents {
		valid[agent.Key] = true
	}
	for _, rule := range rules {
		if len(rule.For) == 0 {
			return fmt.Errorf("rule %q has no scope", rule.Text)
		}
		if slices.Equal(rule.For, []string{"all"}) {
			continue
		}
		slices.Sort(rule.For)
		for index, key := range rule.For {
			if !valid[key] || (index > 0 && rule.For[index-1] == key) {
				return fmt.Errorf("rule %q has an unknown or repeated scope key %q", rule.Text, key)
			}
		}
	}
	return nil
}

// rescopeRules takes only scope changes when there are no new words to fold in.
func rescopeRules(before []kept, out []outRule) ([]Rule, error) {
	scopes := make(map[int64][]string, len(out))
	for _, rule := range out {
		scopes[rule.ID] = rule.For
	}
	if len(scopes) != len(before) || len(out) != len(before) {
		return nil, fmt.Errorf("a scope pass must return every existing rule once")
	}
	rules := make([]Rule, 0, len(before))
	for _, kept := range before {
		scope, ok := scopes[kept.ID]
		if !ok {
			return nil, fmt.Errorf("rule %d is missing from the scope pass", kept.ID)
		}
		rule := kept.Rule
		rule.For = scope
		rule.stored = kept.Text
		rules = append(rules, rule)
	}
	return rules, nil
}
