package sessionrpc

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/wslock"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

const workspaceCreateKind = "workspace.create"

// workspaceCreate is workspace.create: a workspace on a folder (the top of its git checkout, or a plain folder made one) and its lead, started there, as one
// operation like agent.create's. What can be told at once (the name, the folder, a workspace of that name) is refused before any
// operation starts; the rest is the operation's. A name not given comes from the folder's (else "workspace"), the first one free, and so does a
// name a workspace on another folder has; a folder not given is made under config.ProjectsFolder, named as the workspace.
func (e *Env) workspaceCreate(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := createText(params, "name", false)
	if err != nil {
		return nil, err
	}
	if name != "" && (strings.ContainsAny(name, "./") || textsafe.HasUnsafe(name) || !yamlcompat.IsPlainText(name)) {
		return nil, rpc.BadParam("name is a workspace's name: plain text with no dot or slash", "name")
	}
	folder, err := createText(params, "folder", false)
	if err != nil {
		return nil, err
	}
	machine, err := createText(params, "machine", optionalField)
	if err != nil {
		return nil, err
	}
	var on projectdir.Remote // the machine it is made on when not this one
	if machine == joined.NodeIDOf(e.Home) {
		machine = ""
	}
	if err := e.hireRefusal(c, machine); err != nil {
		return nil, err
	}
	if machine != "" {
		if e.Machine == nil {
			return nil, rpc.BadParam("machine "+machine+" is not one this daemon reaches", "machine")
		}
		if on, err = e.Machine(machine); err != nil {
			return nil, adminwrites.Refusal(err)
		}
	}
	texts, err := leadTextParams(params) // the lead's first role and standing context, kept before it starts
	if err != nil {
		return nil, err
	}
	carry, err := e.carryParam(c, params, machine)
	if err != nil {
		return nil, err
	}
	top, git, err := checkFolder(on, folder)
	if err != nil {
		return nil, err
	}
	extra, setups, err := createFolders(params, on, folder, top)
	if err != nil {
		return nil, err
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
		var kept string
		if name, kept, err = e.taken(ws, name, top); err != nil {
			return nil, err
		}
		if kept != "" {
			top, git, retake = kept, true, ws
		}
	} else if err := names.Check(e.DB, names.Workspace, name, 0); err != nil {
		if _, refused := errors.AsType[*names.Refusal](err); refused {
			return nil, rpc.BadParam(err.Error(), "name")
		}
		return nil, err
	}
	by := c.Caller.Actor() // read here: the operation runs beside the connection, which a later hello changes
	lead, err := e.workspaceLead(params, by, machine, retake)
	if err != nil {
		return nil, err
	}
	made := false
	if top == "" {
		if top, made, err = e.madeFolder(on, name); err != nil {
			return nil, err
		}
	}
	undo := func(gitMade bool) { // best effort: a folder left behind is only an empty one
		if on != nil {
			_, _ = on.Project("undo", map[string]any{"path": top, "git_made": gitMade, "folder_made": made}, nodeWait)
			return
		}
		projectdir.Undo(top, gitMade, made)
	}
	if !git { // an agent starts only in a git checkout
		if why := e.initOn(c, on, top); why != nil {
			undo(false)
			return nil, why
		}
	}
	lead.Repo = top
	var registered atomic.Bool // set beside this call, which a timed-out wait leaves running
	res, err := e.operate(c, workspaceCreateKind, name, top, "", func() error {
		ws, err := e.registerWorkspace(retake, name, lead)
		if err != nil {
			return err
		}
		registered.Store(true)
		if err := e.keepFolders(ws, machine, extra, setups); err != nil {
			return fmt.Errorf("workspace %s was made, but it was not started: %w", name, err)
		}
		if err := e.leadTexts(name, texts, by); err != nil {
			return fmt.Errorf("workspace %s was made, but its lead's role and standing context were not kept, so it was not started: "+
				"set them with agent.context.set, then start it: %w", name, err)
		}
		if err := e.keepCarry(name, carry); err != nil {
			return fmt.Errorf("workspace %s was made, but the chats it carries on from were not kept, so it was not started: %w", name, err)
		}
		return nil
	})
	if err != nil && !git && !registered.Load() { // undo what this call did to a folder nothing took
		undo(true)
	}
	return res, err
}

// leadTextParams is the role and base params of workspace.create, those given and found sound.
func leadTextParams(params map[string]any) (map[string]string, error) {
	texts := map[string]string{}
	for _, part := range []string{db.PartRole, db.PartBase} {
		v, ok := params[part]
		if !ok || v == nil {
			continue
		}
		t, isText := v.(string)
		if !isText {
			return nil, rpc.BadParam(part+" is text", part)
		}
		if why := db.InstructionRefusal(part, t); why != "" {
			return nil, rpc.BadParam(why, part)
		}
		texts[part] = t
	}
	return texts, nil
}

// registerWorkspace registers workspace name on top with its lead and is its key; retake, the key of a workspace a failed first start left,
// is taken again instead, checked again under the operation since another retry may have started it.
func (e *Env) registerWorkspace(retake, name string, lead team.RegisterOpts) (string, error) {
	if retake == "" {
		return e.Roster.CreateOn(name, lead)
	}
	if kept, err := e.unstarted(retake, name, lead.Repo); err != nil {
		return "", err
	} else if kept == "" {
		return "", errors.New("workspace " + name + " exists already")
	}
	return retake, nil
}

// unstarted is the folder of workspace ws (its key) when a workspace.create on folder (or none given) may start it again: nothing in
// it but its lead, no task its lead or it holds or opened, and its last workspace.create failed, as a first start that failed after
// registering leaves it. "" refuses.
func (e *Env) unstarted(ws, name, folder string) (string, error) {
	_, id, _ := actor.Parse(ws)
	kept, err := db.UnstartedWorkspace(e.DB, id, name, workspaceCreateKind)
	if err != nil || (folder != "" && folder != kept) {
		return "", err
	}
	return kept, nil
}

// taken is how a workspace.create on folder goes on when workspace ws (its key) has name: kept is ws's folder when a failed first start
// is tried again (see unstarted); else, on another folder, the name it takes, name-2, name-3 and so on. The same folder (or one inside it
// or holding it) or none is refused, so a call made again never makes a second workspace. The create's own transaction refuses the name
// should another call take it first.
func (e *Env) taken(ws, name, folder string) (string, string, error) {
	kept, err := e.unstarted(ws, name, folder)
	if err != nil || kept != "" {
		return name, kept, err
	}
	refused := rpc.Refused("workspace "+name+" exists already", "state", "")
	if folder == "" {
		return "", "", refused
	}
	_, id, _ := actor.Parse(ws)
	fs, err := team.Folders(e.DB, id)
	if err != nil {
		return "", "", err
	}
	if slices.ContainsFunc(fs, func(at string) bool { return team.SameFolder(at, folder) }) {
		return "", "", refused
	}
	name, err = names.Free(e.DB, names.Workspace, 0, name)
	return name, "", err
}

// leadTexts keeps texts as the new workspace's lead's role and standing context, written and OK'd by who: the founder made the team.
func (e *Env) leadTexts(ws string, texts map[string]string, who string) error {
	if len(texts) == 0 {
		return nil
	}
	lead, err := paths.AgentKeyIn(e.DB, ws) // the workspace's first agent, whatever it is called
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

// nodeWait bounds a runner.project call that runs no git of length (check, make, undo).
const nodeWait = time.Minute

// madeFolder is a new workspace's folder under the projects folder of its machine (on, nil for this one): <name>, or <name>-2 and so on
// past one that holds anything or is a workspace's folder already; made says it was made here.
// optionalField marks a param that may be left out.
const optionalField = false

// checkFolder is the given folder's git top and whether it is a checkout, read on its machine (on, nil for this one); none given, nothing.
func checkFolder(on projectdir.Remote, folder string) (top string, git bool, err error) {
	switch {
	case folder == "":
		return "", false, nil
	case on != nil:
		got, err := on.Project("check", map[string]any{"folder": folder}, nodeWait)
		if err != nil {
			return "", false, adminwrites.Refusal(err)
		}
		top, _ = got["top"].(string)
		git, _ = got["git"].(bool)
		return top, git, nil
	}
	if top, git, err = team.Folder(folder); err != nil && team.IsRefusal(err) {
		return "", false, notFound("folder", folder, err.Error())
	}
	return top, git, err
}

func (e *Env) madeFolder(on projectdir.Remote, name string) (top string, made bool, err error) {
	if on == nil {
		top, made, err = projectdir.Make(config.ProjectsFolder.Of(e.Home), name, sysres.OwnName(e.DB, e.Home), e.folderTaken)
		if err != nil {
			return "", false, adminwrites.Refusal(err)
		}
		return top, made, nil
	}
	var taken []string
	rows, err := e.DB.QueryContext(context.Background(), "SELECT folder, added_folders FROM workspaces")
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	for rows.Next() {
		var f, added string
		if err := rows.Scan(&f, &added); err != nil {
			return "", false, err
		}
		fs, err := team.FoldersOf(f, added)
		if err != nil {
			return "", false, err
		}
		taken = append(taken, fs...)
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	got, err := on.Project("make", map[string]any{"name": name, "taken": taken}, nodeWait)
	if err != nil {
		return "", false, adminwrites.Refusal(err)
	}
	top, _ = got["top"].(string)
	made, _ = got["made"].(bool)
	return top, made, nil
}

// folderTaken is whether dir is a workspace's folder already.
func (e *Env) folderTaken(dir string) (bool, error) {
	var held int
	err := e.DB.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM workspaces WHERE folder = ? OR instr(added_folders, ?) > 0", dir, dir).Scan(&held)
	return held > 0, err
}

// initOn makes top a git checkout on its machine (on, nil for this one).
func (e *Env) initOn(c *rpc.Conn, on projectdir.Remote, top string) *rpc.Error {
	if on != nil {
		if _, err := on.Project("init", map[string]any{"path": top}, projectdir.InitLimit+time.Minute); err != nil {
			return adminwrites.Refusal(err)
		}
		return nil
	}
	if _, why := adminwrites.Init(c, top); why != "" {
		return rpc.Refused(top+" could not be made a git checkout: "+why, "state", "")
	}
	return nil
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
		return nil, rpc.Refused("the workspace of "+addr.Ref(agent)+" is being deleted", "state", "")
	}
	return release, nil
}
