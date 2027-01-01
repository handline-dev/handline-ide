package proposalwrites

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/access"
)

// A sandbox ask is answered once, always or not at all. Once lets the asking agent's next fresh session (and the resumes of it) have the
// entry; a new session asks again. Always keeps it on the workspace's list (access.SandboxAlways), which every agent of the workspace
// starts with, until a person takes it off. An approve that names neither is refused, so no path widens a workspace unchosen.
const (
	grantOnce   = "once"
	grantAlways = "always"
)

// isSandboxAsk is whether prop is the settings proposal `hl propose sandbox` drafts.
func isSandboxAsk(prop *Prop) bool { return prop.kind() == "settings" && prop.has(addSandbox) }

// checkedGrant is proposal.decide's grant: once or always, for an approve of a sandbox ask, which must say it; nothing otherwise.
func checkedGrant(value any, decision string, prop *Prop) (string, error) {
	ask := isSandboxAsk(prop) && decision == "approve"
	if value == nil {
		if ask {
			return "", rpc.BadRequestError("a sandbox ask is allowed once or always: name grant", "grant", rpc.InvalidParams)
		}
		return "", nil
	}
	if s, ok := value.(string); ok && ask && (s == grantOnce || s == grantAlways) {
		return s, nil
	}
	return "", rpc.BadRequestError("grant is once or always, for the approve of a sandbox ask", "grant", rpc.InvalidParams)
}

// applySandbox keeps the one entry of a sandbox ask as the person answered it, and has the asking agent start again to take it.
func (e *Env) applySandbox(prop *Prop) (bool, string, error) {
	kind, value, _ := strings.Cut(prop.str(addSandbox), " ")
	if why := team.SandboxEntryProblem(kind, value); why != "" {
		return false, why, nil
	}
	by := prop.str("requested_by")
	asker := paths.WhoKey(e.Home, by)
	entry := team.SandboxEntry{Kind: kind, Value: value}
	grant, _ := e.decisionOf(prop.id())["grant"].(string)
	if grant != grantOnce && grant != grantAlways { // an approve that did not choose, such as an owner's OK on a comment, widens nothing
		return false, "a sandbox ask is allowed once or always: answer it on its card", nil
	}
	tx, err := e.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return false, "", err
	}
	defer func() { _ = tx.Rollback() }()
	said, why, err := e.keepGrant(tx, grant, asker, entry)
	if why != "" || err != nil {
		return false, why, err
	}
	if err := db.SetMeta(tx, db.SettingsByMeta(asker), by); err != nil { // the restart that applies it names the proposer
		return false, "", err
	}
	if err := markApplied(tx, prop); err != nil {
		return false, "", err
	}
	if err := tx.Commit(); err != nil {
		return false, "", err
	}
	if grant != grantOnce && e.Emit != nil {
		_ = e.Emit("agents", "sandbox.always_changed", map[string]any{})
	}
	return true, said, nil
}

// keepGrant keeps entry as grant says, for the asker's next session or on its workspace's list, and says what it lets them do, or why it
// cannot.
func (e *Env) keepGrant(tx *sql.Tx, grant, asker string, entry team.SandboxEntry) (said, why string, err error) {
	if grant == grantOnce {
		if err := access.PutSandboxOnce(tx, asker, entry.Kind, entry.Value, time.Now()); err != nil {
			return "", "", err
		}
		return fmt.Sprintf("%s may %s in its next session; a new session after that asks again", asker, entry.Phrase()), "", nil
	}
	ws, err := access.WorkspaceOf(tx, asker)
	if err != nil {
		return "", "", err
	}
	if ws == "" {
		return "", asker + " is no longer an agent", nil
	}
	// Already on the list is fine: the asker still restarts to take it.
	if _, err := access.AddSandboxAlways(e.Home, ws, entry.Kind, entry.Value, time.Now()); err != nil {
		return "", "", err
	}
	return fmt.Sprintf("every agent of the workspace may %s from its next session", entry.Phrase()), "", nil
}
