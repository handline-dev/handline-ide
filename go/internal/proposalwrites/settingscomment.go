package proposalwrites

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/ownercomments"
)

const raisedWords = "proposal %s raised. Nothing changes until the owner decides it; an approve is applied then, and you are told how it went."

// commentsNS keeps, where no agent can write, each owner comment a settings proposal was approved by, to the proposal's id: a comment
// approves one proposal, and a draft file is any agent's to edit.
const commentsNS = "settings-comments"

// commentMu holds a comment's check that no proposal used it with its record as used, so two asks naming the same comment cannot both
// pass.
var commentMu sync.Mutex

// cardWords follow raisedWords for a proposal raised with a comment that cannot approve it.
const cardWords = " A comment approves no change of %s: the owner decides this one on the proposal itself."

// proposeSettings is proposal.propose of a settings proposal in any of its spellings (settings, rules, sandbox). With comment, the
// owner's comment on an open task the asking agent holds that no other proposal named, it is applied at once as approved by that
// comment: a comment approves one proposal, once, and the proposal keeps its number. One that changes more than a comment may approve
// (cardOnly) is raised for the owner as without it, and the comment stays unused.
func (e *Env) proposeSettings(c *rpc.Conn, kind string, args map[string]any, why string) (any, error) {
	by := c.Caller.Actor()
	asked, problem, err := args, "", error(nil)
	var entry *team.SandboxEntry
	switch kind {
	case "rules":
		asked, problem, err = e.rulesAsSettings(args)
	case "sandbox":
		asked, entry, problem, err = e.sandboxAsSettings(by, args)
	}
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return refuse("%s", problem)
	}
	prop, problem, err := e.settingsDraft(by, asked, why, entry)
	if err != nil {
		return nil, err
	}
	if problem != "" {
		return refuse("%s", problem)
	}
	raw := args["comment"]
	if raw == nil {
		return e.raised(c, prop, fmt.Sprintf(raisedWords, prop.id()))
	}
	mid, ok := rpc.AsInt(raw)
	switch {
	case !ok || mid <= 0:
		return nil, rpc.BadRequestError("comment is a comment's number", "comment", rpc.InvalidParams)
	case c.Caller.Role != "agent":
		return nil, rpc.BadRequestError("comment is an agent's evidence of the owner's OK, not a person's", "comment", rpc.InvalidParams)
	}
	if keys, err := e.cardOnly(prop); err != nil {
		return nil, err
	} else if len(keys) > 0 {
		return e.raised(c, prop, fmt.Sprintf(raisedWords+cardWords, prop.id(), strings.Join(keys, ", ")))
	}
	owner, err := e.ownerComment(c.Caller.Key, mid)
	if err != nil {
		return nil, err
	}
	commentMu.Lock()
	defer commentMu.Unlock()
	kept, name := protected.New(e.Home), strconv.FormatInt(mid, 10)
	if pid, used := kept.Get(commentsNS, name); used {
		return nil, rpc.Refused(fmt.Sprintf("comment %d approved proposal %s already: a comment approves one proposal", mid, pid), "founder", "")
	}
	prop.set("comment", mid)
	if err := kept.Put(commentsNS, name, prop.id()); err != nil {
		return refuse("could not keep comment %d as used, so nothing was raised: %v", mid, err)
	}
	return e.raisedAs(c, prop, "", &owner)
}

// cardOnly are the settings prop changes that no comment approves, sorted: every one but settingsreg's few (ByComment), and a model of
// another tool than its agent runs on (the first tool, for the cluster's), since each tool keeps the sandbox and the permissions its own
// way. The text of a comment is never read, so it can stand only for a change that widens nothing a session may run, read or reach.
func (e *Env) cardOnly(prop *Prop) ([]string, error) {
	changed := prop.sets()
	maps.Copy(changed, prop.resets()) // a reset's value is the default it goes back to
	if prop.has(addSandbox) {
		changed["sandbox_allow"] = ""
	}
	var out []string
	for _, k := range sortedKeys(changed) {
		if d, ok := settingsreg.Lookup(k); !ok || !d.ByComment() {
			out = append(out, k)
			continue
		}
		if k != "model" {
			continue
		}
		own := team.DefaultVendor
		if prop.str("scope") == settingsreg.Agent {
			agent, err := e.Settings.Target(settingsreg.Agent, prop.str("name"))
			if err != nil {
				return nil, err
			}
			cfg, err := e.roster().Read(agent)
			if err != nil {
				return nil, err
			}
			own, _, _ = team.Parts(cfg)
		}
		if tool, _, known := team.ModelTool(team.ToolModels(e.Home), own, changed[k]); known && tool != own {
			out = append(out, "model to another tool")
		}
	}
	return out, nil
}

// ownerComment is the owner whose comment mid is, on an open task agent holds: their OK of one proposal. Who wrote it, and on which
// task, is the record the daemon kept where no agent writes when an owner added it (ownercomments); a comment with none is refused,
// whatever the board's row says.
func (e *Env) ownerComment(agent string, mid int64) (rpc.Caller, error) {
	m, err := db.GetComment(e.DB, mid)
	if err != nil {
		return rpc.Caller{}, err
	}
	if m == nil {
		return rpc.Caller{}, rpc.NotFoundError(fmt.Sprintf("no comment %d", mid))
	}
	author, kept := ownercomments.Author(e.Home, m.TaskID, mid)
	if !kept {
		return rpc.Caller{}, rpc.Refused(fmt.Sprintf("comment %d is not a comment the owner wrote here: only an owner's own comment is their OK", mid), "founder", "")
	}
	if !owners.Is(e.Home, author) {
		return rpc.Caller{}, rpc.Refused(fmt.Sprintf("comment %d is not an owner's: only an owner's own comment is their OK", mid), "founder", "")
	}
	task, err := db.GetTask(e.DB, m.TaskID)
	if err != nil {
		return rpc.Caller{}, err
	}
	if task == nil || task.Owner != agent || task.DoneAt.Valid || task.DiscardedAt.Valid {
		return rpc.Caller{}, rpc.Refused(fmt.Sprintf("comment %d is not on an open task you hold: name the owner's comment on your task", mid), "founder", "")
	}
	return rpc.Caller{Kind: "person", Key: author, Role: "owner", Info: map[string]any{"kind": "person", "key": author, "name": author}}, nil
}
