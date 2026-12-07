package sessionrpc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/wslock"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
)

const workspaceCreateKind = "workspace.create"

// workspaceCreate is workspace.create: a workspace on a folder (the top of its git checkout, or a plain folder made one) and its lead, started there, as one
// operation like agent.create's. What can be told at once (the name, the folder, a workspace of that name) is refused before any
// operation starts; the rest is the operation's. A name not given comes from the folder's (else "workspace"), the first one free; a
// folder not given is made under team.Projects, named as the workspace.
func (e *Env) workspaceCreate(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := createText(params, "name", false)
	if err != nil {
		return nil, err
	}
	if name != "" && (strings.ContainsAny(name, "./") || textsafe.HasUnsafe(name) || !yamlcompat.IsPlainText(name)) {
		return nil, bad("name is a workspace's name: plain text with no dot or slash", "name")
	}
	folder, err := createText(params, "folder", false)
	if err != nil {
		return nil, err
	}
	texts := map[string]string{} // the lead's first role and standing context, kept before it starts
	for _, part := range []string{db.PartRole, db.PartBase} {
		v, ok := params[part]
		if !ok || v == nil {
			continue
		}
		t, isText := v.(string)
		if !isText {
			return nil, bad(part+" is text", part)
		}
		if why := db.InstructionRefusal(part, t); why != "" {
			return nil, bad(why, part)
		}
		texts[part] = t
	}
	top, git := "", false
	if folder != "" {
		if top, git, err = team.Folder(folder); err != nil {
			if team.IsRefusal(err) {
				return nil, notFound("folder", folder, err.Error())
			}
			return nil, err
		}
	}
	retake := "" // the key of a workspace a failed first start left behind, which this call starts again
	if name == "" {
		from := "workspace"
		if w := names.From(filepath.Base(top)); top != "" && w != "" {
			from = w
		}
		if name, err = names.Free(e.DB, names.Workspace, 0, from); err != nil {
			return nil, err
		}
	} else if ws, err := paths.WorkspaceKeyIn(e.DB, name); err != nil {
		return nil, err
	} else if ws != "" {
		kept, err := e.unstarted(ws, name, top)
		if err != nil {
			return nil, err
		}
		if kept == "" {
			return nil, rpc.Refused("workspace "+name+" exists already", "state", "")
		}
		top, git, retake = kept, true, ws
	} else if err := names.Check(e.DB, names.Workspace, name, 0); err != nil {
		if _, refused := errors.AsType[*names.Refusal](err); refused {
			return nil, bad(err.Error(), "name")
		}
		return nil, err
	}
	made := false
	if top == "" {
		if top, made, err = e.madeFolder(name); err != nil {
			return nil, err
		}
	}
	if !git { // an agent starts only in a git checkout
		if _, why := adminwrites.Init(c, top); why != "" {
			if made {
				os.Remove(top) // best effort: a folder left behind is only an empty one
			}
			return nil, rpc.Refused(top+" could not be made a git checkout: "+why, "state", "")
		}
	}
	by := c.Caller.Actor()     // read here: the operation runs beside the connection, which a later hello changes
	var registered atomic.Bool // set beside this call, which a timed-out wait leaves running
	res, err := e.operate(c, workspaceCreateKind, name, top, "", func() error {
		if retake != "" { // again under the operation: another retry may have started it since
			if kept, err := e.unstarted(retake, name, top); err != nil {
				return err
			} else if kept == "" {
				return errors.New("workspace " + name + " exists already")
			}
		} else if _, err := e.Roster.Create(name, top); err != nil {
			return err
		}
		registered.Store(true)
		if err := e.leadTexts(name, texts, by); err != nil {
			return fmt.Errorf("workspace %s was made, but its lead's role and standing context were not kept, so it was not started: "+
				"set them with agent.context.set, then start it: %w", name, err)
		}
		return nil
	})
	if err != nil && !git && !registered.Load() { // undo what this call did to a folder nothing took; best effort
		os.RemoveAll(filepath.Join(top, ".git"))
		if made {
			os.Remove(top) // Remove takes no folder with anything else in it
		}
	}
	return res, err
}

// unstarted is the folder of workspace ws (its key) when a workspace.create on folder (or none given) may start it again: nothing in
// it but its lead, no task its lead or it holds or opened, and its last workspace.create failed, as a first start that failed after
// registering leaves it. "" refuses.
func (e *Env) unstarted(ws, name, folder string) (string, error) {
	ctx := context.Background()
	_, id, _ := actor.Parse(ws)
	var kept string
	var lead sql.NullInt64
	if err := e.DB.QueryRowContext(ctx, "SELECT folder, lead FROM workspaces WHERE id = ?", id).Scan(&kept, &lead); err != nil {
		return "", err
	}
	if !lead.Valid || (folder != "" && folder != kept) {
		return "", nil
	}
	var others, tasks int
	if err := e.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM agents WHERE workspace = ? AND id != ?", id, lead.Int64).Scan(&others); err != nil {
		return "", err
	}
	who := []any{actor.Key(actor.Agent, lead.Int64), ws}
	if err := e.DB.QueryRowContext(ctx, "SELECT COUNT(*) FROM tasks WHERE owner IN (?, ?) OR opened_by IN (?, ?)", append(who, who...)...).Scan(&tasks); err != nil {
		return "", err
	}
	var last string // a lead that started, or is starting, is not started twice
	err := e.DB.QueryRowContext(ctx, "SELECT state FROM operations WHERE kind = ? AND agent = ? AND state != 'running' ORDER BY updated_at DESC, rowid DESC LIMIT 1",
		workspaceCreateKind, name).Scan(&last)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return "", err
	}
	if others > 0 || tasks > 0 || last != "failed" {
		return "", nil
	}
	return kept, nil
}

// leadTexts keeps texts as the new workspace's lead's role and standing context, written and OK'd by who: the founder made the team.
func (e *Env) leadTexts(ws string, texts map[string]string, who string) error {
	if len(texts) == 0 {
		return nil
	}
	lead, err := paths.AgentKeyIn(e.DB, ws+"/"+names.Lead)
	if err != nil {
		return err
	}
	if lead == "" {
		return errors.New("the lead of " + ws + " is not registered")
	}
	tx, err := e.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	now := e.now().Unix()
	for _, part := range []string{db.PartRole, db.PartBase} {
		if t, ok := texts[part]; ok {
			if _, err := db.SetInstruction(tx, lead, part, t, who, who, now); err != nil {
				return err
			}
		}
	}
	return tx.Commit()
}

// madeFolder is a new workspace's folder under team.Projects: <name>, or <name>-2 and so on past one that holds anything or is
// a workspace's folder already; made says it was made here. Projects inside a git checkout is refused: the checkout's top would be
// the workspace's folder, not the one made.
func (e *Env) madeFolder(name string) (top string, made bool, err error) {
	projects := team.Projects(e.Home)
	if projects == "" {
		return "", false, bad("this Mac user has no home folder to make a workspace's folder in: give folder", "folder")
	}
	for i := 1; i < 1000; i++ {
		dir := filepath.Join(projects, name)
		if i > 1 {
			dir = fmt.Sprintf("%s-%d", dir, i)
		}
		if ents, err := os.ReadDir(dir); err == nil && len(ents) > 0 {
			continue
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			continue // a file, or a folder it cannot read
		}
		var held int
		if err := e.DB.QueryRow("SELECT COUNT(*) FROM workspaces WHERE folder = ? OR instr(added_folders, ?) > 0", dir, dir).Scan(&held); err != nil {
			return "", false, err
		} else if held > 0 {
			continue
		}
		_, statErr := os.Stat(dir)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return "", false, rpc.Refused("could not make "+dir+": "+err.Error(), "state", "")
		}
		made = errors.Is(statErr, os.ErrNotExist)
		top, _, err := team.Folder(dir)
		if err == nil && top != filepath.Clean(dir) {
			err = rpc.Refused(projects+" is inside the git checkout "+top+": give folder", "state", "")
		}
		if err != nil && made {
			os.Remove(dir)
		}
		return top, made, err
	}
	return "", false, rpc.Refused("no free folder for "+name+" in "+projects, "state", "")
}

// useWorkspace holds the workspace agent is in (or would be: a new agent's workspace/name, a new workspace's name) against its delete while a call starts or adds
// an agent there. A workspace that does not exist yet needs no hold.
func (e *Env) useWorkspace(agent string) (release func(), err error) {
	var ws string
	if e.DB == nil {
		return func() {}, nil
	}
	if k, id, ok := actor.Parse(agent); ok && k == actor.Agent {
		var n int64
		if err := e.DB.QueryRow("SELECT workspace FROM agents WHERE id = ?", id).Scan(&n); err == nil {
			ws = actor.Key(actor.Workspace, n)
		} else if !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
	} else {
		wsName, _, _ := strings.Cut(agent, "/")
		if ws, err = paths.WorkspaceKeyIn(e.DB, wsName); err != nil {
			return nil, err
		}
	}
	if ws == "" {
		return func() {}, nil
	}
	release, ok := wslock.Use(e.Home, ws)
	if !ok {
		return nil, rpc.Refused("the workspace of "+agent+" is being deleted", "state", "")
	}
	return release, nil
}
