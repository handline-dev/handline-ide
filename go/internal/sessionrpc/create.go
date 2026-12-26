package sessionrpc

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/outcome"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/operations"
	"github.com/handline/handline/go/protocol/rpc"
)

// agent.create is `hl agent register` followed by `hl spawn` as one long-running operation. It answers at once with the operation's id; a
// goroutine registers the agent (team.Roster.Register) and starts it through Controls.Start, the path session.start takes, and each step
// is a row update and an operation.progress event on the operations topic. The operation row and the request_id's reply are written in
// one transaction before the goroutine starts, so a retry after a lost reply starts nothing again. A failure in the start leaves the agent
// registered, as the two verbs would, and the operation says so; nothing is cleaned up.

const (
	createKind   = "agent.create"
	createKeep   = policy.CreateOperationKeep
	createSteps  = 2
	stepRegister = "register"
	stepStart    = "start"
)

func (e *Env) create(c *rpc.Conn, params map[string]any) (any, error) {
	name, err := createText(params, "name", false)
	if err != nil {
		return nil, err
	}
	if name != "" && (strings.Contains(name, "/") || textsafe.HasUnsafe(name) || !yamlcompat.IsPlainText(name)) {
		return nil, rpc.BadParam("name is an agent's name, plain text", "name")
	}
	if strings.Contains(name, ".") {
		return nil, rpc.BadParam("name is a plain name in its workspace, with no dot", "name")
	}
	role, err := createText(params, "role", false)
	if err != nil {
		return nil, err
	}
	effort, err := createText(params, "effort", false)
	if err != nil {
		return nil, err
	}
	templateKey, jobKey, role, effort, err := fromTemplate(params, role, effort)
	if err != nil {
		return nil, err
	}
	if role == "" {
		role = DefaultRole
	}
	if effort != "" {
		if why := settingsreg.EffortProblem(effort); why != "" {
			return nil, rpc.BadParam(why, "effort")
		}
	}
	if params["account"] != nil {
		return nil, rpc.BadParam("a new agent's account is chosen when it starts; none can be named yet", "account")
	}
	workspace, err := createText(params, "workspace", true)
	if err != nil {
		return nil, err
	}
	if err := e.hireInto(c, workspace); err != nil {
		return nil, err
	}
	folder, err := createText(params, "folder", false)
	if err != nil {
		return nil, err
	}
	base, err := createText(params, "base", false)
	if err != nil {
		return nil, err
	}
	model, err := createText(params, "model", false)
	if err != nil {
		return nil, err
	}
	name, repo, err := e.inWorkspace(workspace, name, folder)
	if err != nil {
		return nil, err
	}
	if paths.AgentKey(e.Home, name) != "" {
		return nil, rpc.Refused(name+" is already an agent", "state", "")
	}

	opts := team.RegisterOpts{Role: role, Repo: repo, Template: templateKey, Job: jobKey}
	if actor.IsPerson(c.Caller.Key) {
		opts.Owner = c.Caller.Key
	}
	if model != "" {
		opts.Model = &model
	}
	if effort != "" {
		opts.Effort = &effort
	}
	return e.operate(c, createKind, name, repo, base, func() error {
		_, err := e.Roster.Register(name, opts)
		return err
	})
}

// DefaultRole is a new agent's role when none is typed.
const DefaultRole = "Helps with anything in this workspace."

// inWorkspace is the workspace/name Register takes for agent name of workspace who (its key or name), and the folder of it the agent works
// in: folder, one of the workspace's, or its default when "". A name "" is the first plain name free there (names.Plain).
func (e *Env) inWorkspace(who, name, folder string) (qualified, works string, err error) {
	var q sqltext.SQL = "SELECT id, name FROM workspaces WHERE name = ?"
	arg := any(who)
	if k, n, ok := actor.Parse(who); ok && k == actor.Workspace {
		q, arg = "SELECT id, name FROM workspaces WHERE id = ?", n
	}
	var id int64
	var ws string
	if err := e.DB.QueryRowContext(context.Background(), string(q), arg).Scan(&id, &ws); errors.Is(err, sql.ErrNoRows) {
		return "", "", notFound("workspace", who, "no workspace "+who)
	} else if err != nil {
		return "", "", err
	}
	if name == "" {
		if name, err = names.Free(e.DB, names.Agent, id, names.Plain...); err != nil {
			return "", "", err
		}
	}
	fs, err := team.Folders(e.DB, id)
	if err != nil {
		return "", "", err
	}
	if len(fs) == 0 {
		return "", "", rpc.Refused("workspace "+ws+" has no folder to work in yet", "state", "")
	}
	works = fs[0]
	if folder != "" {
		works = ""
		kept, _, ferr := team.Folder(folder) // as the workspace keeps it: a checkout's top, ~ expanded
		for _, f := range fs {
			if ferr == nil && f == kept {
				works = f
			}
		}
		if works == "" {
			return "", "", rpc.BadParam("folder is one of workspace "+ws+"'s folders", "folder")
		}
	}
	return ws + "/" + name, works, nil
}

// operate runs register and then starts agent name as operation kind (agent.create, workspace.create), and answers once it ended.
func (e *Env) operate(c *rpc.Conn, kind, name, repo, base string, register func() error) (any, error) {
	release, err := e.useWorkspace(name)
	if err != nil {
		return nil, err
	}
	op := newOperationID()
	operations.Begin(op) // before the row exists, so nothing reads a running row of a live operation as dead
	result, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		rows, qerr := tx.Query("SELECT id FROM operations WHERE kind = ? AND agent = ? AND state = 'running'", kind, name)
		if qerr != nil {
			return nil, qerr
		}
		var others []string
		for rows.Next() {
			var id string
			if qerr = rows.Scan(&id); qerr != nil {
				rows.Close()
				return nil, qerr
			}
			others = append(others, id)
		}
		if qerr = errors.Join(rows.Err(), rows.Close()); qerr != nil {
			return nil, qerr
		}
		for _, id := range others {
			if operations.Live(id) {
				return nil, rpc.Refused(name+" is already being created", "state", "")
			}
		}
		now := e.now().Unix()
		if _, qerr = tx.Exec("DELETE FROM operations WHERE kind = ? AND updated_at < ?", kind, now-int64(createKeep/time.Second)); qerr != nil {
			return nil, qerr
		}
		if _, qerr = tx.Exec("INSERT INTO operations(id, kind, state, step, steps_done, steps_total, message, agent, created_at, updated_at) "+
			"VALUES(?, ?, 'running', NULL, 0, ?, ?, ?, ?, ?)", op, kind, createSteps, "creating "+name, name, now, now); qerr != nil {
			return nil, qerr
		}
		return map[string]any{"accepted": true, "said": "creating " + name, "operation": op}, nil
	})
	if err != nil {
		operations.End(op)
		release()
		return nil, err
	}
	e.announce(op)
	ran := make(chan struct{})
	go func() {
		defer close(ran)
		defer release()
		e.runCreate(op, name, repo, base, register, callOf(c))
	}()
	if _, err := outcome.Wait(e.Wait, c.Done(), func() (bool, error) {
		select {
		case <-ran:
			return true, nil
		default:
			return false, nil
		}
	}); err != nil {
		return nil, err
	}
	if err := e.createOutcome(result); err != nil {
		return nil, err
	}
	return result, nil
}

// createOutcome turns agent.create's reply into how its operation ended: done (the agent is up), or refused with why. One still
// running after the wait cannot be undone half way, so the refusal says what it reached and that it goes on; the operations topic tells
// how it ends. Also the Refresh of a retried call.
func (e *Env) createOutcome(reply map[string]any) error {
	op, _ := reply["operation"].(string)
	var state string
	var message, resultJSON sql.NullString
	if err := e.DB.QueryRow("SELECT state, message, result_json FROM operations WHERE id = ?", op).Scan(&state, &message, &resultJSON); err != nil {
		return err
	}
	switch state {
	case "done":
		reply["said"] = message.String
		return nil
	case "failed":
		r := rpc.Refused(message.String, "state", "")
		r.Data["operation"] = op
		if resultJSON.Valid {
			var res map[string]any
			if json.Unmarshal([]byte(resultJSON.String), &res) == nil {
				r.Data["registered"] = res["registered"]
			}
		}
		return r
	}
	r := rpc.Refused(fmt.Sprintf("not finished in time (%s): nothing was undone, it goes on, and the operations topic tells how it ends", message.String), "state", "")
	r.Data["operation"] = op
	return r
}

func (e *Env) runCreate(op, name, repo, base string, register func() error, call Call) {
	step := stepRegister
	var began int64
	defer operations.End(op)
	defer func() {
		if r := recover(); r != nil { // whatever stopped it is the operation's message, never a dead goroutine
			e.endAction(began, actions.Failed, fmt.Sprintf("Starting %s failed: %v", name, r))
			e.progress(op, map[string]any{"state": "failed", "message": fmt.Sprintf("%s failed: %v", step, r),
				"result": map[string]any{"agent": name, "registered": step == stepStart}})
		}
	}()
	e.progress(op, map[string]any{"step": step, "message": "registering " + name})
	if err := register(); err != nil { // the rows may be in with only the folders failing after them
		e.progress(op, map[string]any{"state": "failed", "message": fmt.Sprintf("%s failed: %v", step, err),
			"result": map[string]any{"agent": name, "registered": paths.AgentKey(e.Home, name) != ""}})
		return
	}
	step = stepStart
	e.progress(op, map[string]any{"step": step, "steps_done": 1, "message": "starting " + name})
	// started by its key, as session.start does: the launch command, the desk's holder and the trust lines carry what Start is given
	key, err := paths.AgentKeyIn(e.DB, name)
	if err == nil && key == "" {
		err = fmt.Errorf("%s is not found after registering", name)
	}
	if err != nil {
		e.progress(op, map[string]any{"state": "failed", "message": fmt.Sprintf("%s failed: %v", step, err),
			"result": map[string]any{"agent": name, "registered": true}})
		return
	}
	began = e.beginAction(actions.KindAgentStart, key, stepStart)
	ok, said, err := e.Controls.Start(call, key, repo, base)
	said = strings.TrimSpace(said)
	switch {
	case err != nil:
		e.endAction(began, actions.Failed, fmt.Sprintf("Starting %s failed: %v", name, err))
		e.progress(op, map[string]any{"state": "failed", "message": fmt.Sprintf("%s failed: %v", step, err),
			"result": map[string]any{"agent": name, "registered": true}})
	case !ok:
		e.endAction(began, actions.Failed, fmt.Sprintf("%s is registered; starting it failed: %s", name, said))
		e.progress(op, map[string]any{"state": "failed", "message": fmt.Sprintf("%s is registered; starting it failed: %s", name, said),
			"result": map[string]any{"agent": name, "registered": true}})
	default:
		e.endAction(began, actions.Done, said)
		e.progress(op, map[string]any{"state": "done", "step": nil, "steps_done": createSteps, "message": said,
			"result": map[string]any{"agent": name, "registered": true}})
	}
}

// progress changes an operation's row and tells the operations topic, in that order.
func (e *Env) progress(op string, fields map[string]any) {
	sets, args := []sqltext.SQL{"updated_at = ?"}, []any{e.now().Unix()}
	for _, k := range []sqltext.SQL{"state", "step", "steps_done", "message"} {
		if v, has := fields[string(k)]; has {
			sets, args = append(sets, k+" = ?"), append(args, v)
		}
	}
	if r, has := fields["result"]; has {
		b, _ := json.Marshal(r)
		sets, args = append(sets, "result_json = ?"), append(args, string(b))
	}
	if _, err := e.DB.ExecContext(context.Background(), string("UPDATE operations SET "+sqltext.Join(sets, ", ")+" WHERE id = ?"), append(args, op)...); err != nil {
		return
	}
	e.announce(op)
}

// announce sends the operation as the row holds it.
func (e *Env) announce(op string) {
	if e.Emit == nil {
		return
	}
	var kind, state, agent string
	var step, message, resultJSON sql.NullString
	var done int64
	var total sql.NullInt64
	if err := e.DB.QueryRow("SELECT kind, state, step, steps_done, steps_total, message, result_json, agent FROM operations WHERE id = ?", op).
		Scan(&kind, &state, &step, &done, &total, &message, &resultJSON, &agent); err != nil {
		return
	}
	data := map[string]any{"id": op, "kind": kind, "state": state, "step": nullable(step), "steps_done": done, "steps_total": nil,
		"message": nullable(message), "result": nil, "agent": agent}
	if total.Valid {
		data["steps_total"] = total.Int64
	}
	if resultJSON.Valid && resultJSON.String != "" {
		var r any
		if json.Unmarshal([]byte(resultJSON.String), &r) == nil {
			data["result"] = r
		}
	}
	e.Emit("operations", "operation.progress", data, agent)
}

func nullable(s sql.NullString) any {
	if s.Valid {
		return s.String
	}
	return nil
}

func (e *Env) now() time.Time {
	if e.Now != nil {
		return e.Now()
	}
	return time.Now()
}

func newOperationID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func notFound(what, name, msg string) error {
	err := rpc.NotFoundError(msg)
	err.Data = map[string]any{"what": what, "name": name}
	return err
}

// createText is a param that is text and not blank; absent is "" when it is not required.
func createText(p map[string]any, key string, required bool) (string, error) {
	v := p[key]
	if v == nil && !required {
		return "", nil
	}
	s, ok := v.(string)
	if ok && !required && strings.TrimSpace(s) == "" {
		return "", nil // an optional field left blank is one not given: its default
	}
	if !ok || strings.TrimSpace(s) == "" {
		return "", rpc.BadParam(key+" is text and not empty", key)
	}
	return s, nil
}
