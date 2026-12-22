package lessons

import (
	"database/sql"
	"encoding/json"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
)

// RuleAgent describes an agent to the rules fold. The fold uses only the key to address an agent.
type RuleAgent struct {
	Key  string `json:"key"`
	Name string `json:"name"`
	Role string `json:"role"`
}

// OwnedRuleAgents lists the person's agents by key order. The caller resolves inherited roles and removes temps.
func OwnedRuleAgents(q db.Q, person string) ([]RuleAgent, error) {
	return db.Collect[RuleAgent](q.Query("SELECT id, name FROM agents WHERE owner = ? ORDER BY id", person))(func(rows *sql.Rows) (RuleAgent, error) {
		var agent RuleAgent
		var id int64
		err := rows.Scan(&id, &agent.Name)
		agent.Key = actor.Key(actor.Agent, id)
		return agent, err
	})
}

// RulesNeedScope reports whether the person has any unscoped live rule or their scoped roster has changed.
func RulesNeedScope(q db.Q, person string, agents []RuleAgent) (bool, error) {
	var needs bool
	err := q.QueryRow(`SELECT EXISTS(
		SELECT 1 FROM lessons WHERE agent = ? AND removed_at IS NULL
		AND (rule_scope = '' OR NOT EXISTS (SELECT 1 FROM rule_scope_rosters WHERE person = ? AND agents = ?))
	)`, person, person, ruleRosterJSON(agents)).Scan(&needs)
	return needs, err
}

// SetRuleRoster records the roster for a successful scope pass.
func SetRuleRoster(q db.Q, person string, agents []RuleAgent) error {
	_, err := q.Exec(`INSERT INTO rule_scope_rosters(person, agents) VALUES (?, ?)
		ON CONFLICT(person) DO UPDATE SET agents = excluded.agents`, person, ruleRosterJSON(agents))
	return err
}

func ruleRosterJSON(agents []RuleAgent) string {
	if len(agents) == 0 {
		return "[]"
	}
	raw, _ := json.Marshal(agents)
	return string(raw)
}

// SetRuleScope updates only the scope of an existing rule.
func SetRuleScope(q db.Q, id int64, scope []string) error {
	_, err := q.Exec("UPDATE lessons SET rule_scope = ? WHERE id = ?", ruleScopeJSON(scope), id)
	return err
}

func ruleScopeJSON(scope []string) string {
	if len(scope) == 0 {
		return ""
	}
	raw, _ := json.Marshal(scope)
	return string(raw)
}

// RulesForLaunch reads the rules in scope for agent, including any rules waiting for their first scope.
// An agent outside the last roster gets every rule until it has been included in a scope pass.
func RulesForLaunch(q db.Q, person, agent string) ([]Lesson, error) {
	return readLessons(q, `AND (
		rule_scope = ''
		OR EXISTS (SELECT 1 FROM json_each(NULLIF(rule_scope, '')) WHERE value IN ('all', ?))
		OR NOT EXISTS (
			SELECT 1 FROM rule_scope_rosters AS roster, json_each(roster.agents)
			WHERE roster.person = ? AND json_extract(value, '$.key') = ?
		)
	)`, person, agent, person, agent)
}
