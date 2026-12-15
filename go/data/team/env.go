package team

import (
	"database/sql"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

// An environment variable a person sets for agents is the setting env.<NAME>, kept at the cluster, a workspace or an agent as a row of
// env_values; the narrowest value wins. Each session gets them at launch.

// EnvPrefix starts an environment variable's setting key.
const EnvPrefix = "env."

// The scopes as env_values names them; a workspace's target is its id, an agent's its key, the cluster's "".
const (
	envCluster   = "cluster"
	envWorkspace = "workspace"
	envAgent     = "agent"
)

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// EnvName is the variable key names: "" when key is no environment variable's key or names one Handline keeps (HANDLINE_*).
func EnvName(key string) string {
	name, ok := strings.CutPrefix(key, EnvPrefix)
	if !ok || !EnvNameOK(name) {
		return ""
	}
	return name
}

// EnvNameOK is whether name is a variable a person may set: a shell name, not one of Handline's own.
func EnvNameOK(name string) bool {
	return envName.MatchString(name) && !strings.HasPrefix(strings.ToUpper(name), "HANDLINE_")
}

// AgentWorkspace is the id of agent's workspace; ok is false for one in none.
func AgentWorkspace(q db.Q, agent string) (int64, bool, error) {
	k, id, ok := actor.Parse(agent)
	if !ok || k != actor.Agent {
		return 0, false, nil
	}
	var ws int64
	err := q.QueryRow("SELECT workspace FROM agents WHERE id = ? AND workspace IS NOT NULL", id).Scan(&ws)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return ws, err == nil, err
}

// EnvTarget is the target that keeps the variables and secrets of target at scope: a seat's are its agent's, any other's its own.
func EnvTarget(q db.Q, scope, target string) (string, error) {
	if scope != envAgent {
		return target, nil
	}
	return paths.KnowsAs(q, target)
}

// EnvAt is each variable with a value of its own at scope and target, by name.
func EnvAt(q db.Q, scope, target string) (map[string]string, error) {
	rows, err := q.Query("SELECT name, value FROM env_values WHERE scope = ? AND target = ?", scope, target)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, v string
		if err := rows.Scan(&name, &v); err != nil {
			return nil, err
		}
		if EnvNameOK(name) {
			out[name] = v
		}
	}
	return out, rows.Err()
}

// SetEnv keeps value as the variable's at scope and target (EnvTarget); nil takes this scope's value away.
func SetEnv(q db.Q, scope, target, name string, value *string) error {
	if !EnvNameOK(name) {
		return fmt.Errorf("%q is not a variable a person may set", name)
	}
	target, err := EnvTarget(q, scope, target)
	if err != nil {
		return err
	}
	if value == nil {
		_, err := q.Exec("DELETE FROM env_values WHERE scope = ? AND target = ? AND name = ?", scope, target, name)
		return err
	}
	_, err = q.Exec("INSERT INTO env_values(scope, target, name, value) VALUES(?, ?, ?, ?) "+
		"ON CONFLICT(scope, target, name) DO UPDATE SET value = excluded.value", scope, target, name, *value)
	return err
}

// EnvLayers are the variables at the cluster, agent's workspace and agent (EnvTarget), widest first.
func EnvLayers(q db.Q, agent string) ([]map[string]string, error) {
	agent, err := EnvTarget(q, envAgent, agent)
	if err != nil {
		return nil, err
	}
	targets := [][2]string{{envCluster, ""}}
	ws, ok, err := AgentWorkspace(q, agent)
	if err != nil {
		return nil, err
	}
	if ok {
		targets = append(targets, [2]string{envWorkspace, strconv.FormatInt(ws, 10)})
	}
	targets = append(targets, [2]string{envAgent, agent})
	out := make([]map[string]string, 0, len(targets))
	for _, t := range targets {
		m, err := EnvAt(q, t[0], t[1])
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

// AgentEnv is the variables agent's session is given: each at the narrowest scope that has it.
func AgentEnv(q db.Q, agent string) (map[string]string, error) {
	layers, err := EnvLayers(q, agent)
	if err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, m := range layers {
		for k, v := range m {
			out[k] = v
		}
	}
	return out, nil
}
