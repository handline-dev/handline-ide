package daemon

import (
	"database/sql"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/team"
)

func codexSession(home string, db *sql.DB, agent string) bool {
	account, err := team.CurrentAccount(db, agent)
	return err == nil && account != "" && team.AccountVendor(home, account) == codex.Vendor
}
