package db

import (
	"database/sql"
	"errors"
)

// GitHubRefusal is where an agent's last push was refused: the machine (node id) and the repository (owner/name).
type GitHubRefusal struct{ Node, Repo string }

// GitHubRefusalOf is the refusal kept for agent, ok false for none.
func GitHubRefusalOf(q Q, agent string) (r GitHubRefusal, ok bool, err error) {
	err = q.QueryRow("SELECT node, repo FROM agent_github_refusals WHERE agent = ?", agent).Scan(&r.Node, &r.Repo)
	if errors.Is(err, sql.ErrNoRows) {
		return GitHubRefusal{}, false, nil
	}
	return r, err == nil, err
}

// NoteGitHubRefused keeps that a push of agent's to repo on node was refused at time at. One that happened before what is kept changes nothing.
func NoteGitHubRefused(q Q, agent, node, repo string, at int64) error {
	_, err := q.Exec("INSERT INTO agent_github_refusals(agent, node, repo, at) VALUES(?, ?, ?, ?) "+
		"ON CONFLICT(agent) DO UPDATE SET node = excluded.node, repo = excluded.repo, at = excluded.at WHERE excluded.at >= at",
		agent, node, repo, at)
	return err
}

// NoteGitHubAccepted clears the refusal kept for agent when a push of repo on node was accepted at time at or after it.
func NoteGitHubAccepted(q Q, agent, node, repo string, at int64) error {
	_, err := q.Exec("DELETE FROM agent_github_refusals WHERE agent = ? AND node = ? AND repo = ? AND at <= ?", agent, node, repo, at)
	return err
}

// GitHubRefusedOn is the agents whose refusal was on node.
func GitHubRefusedOn(q Q, node string) ([]string, error) {
	return Collect[string](q.Query("SELECT agent FROM agent_github_refusals WHERE node = ?", node))(func(rs *sql.Rows) (a string, err error) {
		return a, rs.Scan(&a)
	})
}

// ClearGitHubRefusal forgets agent's refusal.
func ClearGitHubRefusal(q Q, agent string) error {
	_, err := q.Exec("DELETE FROM agent_github_refusals WHERE agent = ?", agent)
	return err
}
