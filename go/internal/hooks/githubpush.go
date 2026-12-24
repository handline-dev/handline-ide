package hooks

import (
	"database/sql"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

// GitHubPush is the field hl adds to the PostToolUse of a Bash call that ran a git push to GitHub: {outcome, repo} as session.PushResult says.
const GitHubPush = "handline_github_push"

// noteGitHubPush keeps a push GitHub refused for the agent's machine, or clears it when a push of that repository there is accepted. The
// machine is the runner its session is on, else this one.
func noteGitHubPush(tx *sql.Tx, home, agent string, raw map[string]any, at int64) error {
	push, _ := raw[GitHubPush].(map[string]any)
	outcome, _ := push["outcome"].(string)
	repo, _ := push["repo"].(string)
	if outcome == "" || repo == "" {
		return nil
	}
	node := joined.NodeIDOf(home)
	handle, err := db.Terminal(tx, agent)
	if err != nil {
		return err
	}
	if runner, _, on := term.OnRunner(handle); on {
		node = runner
	}
	if outcome == "refused" {
		return db.NoteGitHubRefused(tx, agent, node, repo, at)
	}
	return db.NoteGitHubAccepted(tx, agent, node, repo, at)
}
