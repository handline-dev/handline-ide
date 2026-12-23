package cmdruns

import "github.com/handline/handline/go/data/db"

// Start records agent's run of command for block in terminal, with no secrets.
func Start(q db.Q, b Block, terminal, agent, command string, started int64) (Run, error) {
	return StartWith(q, b, terminal, agent, command, started, nil)
}
