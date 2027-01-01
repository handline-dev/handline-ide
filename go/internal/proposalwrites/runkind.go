package proposalwrites

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/cmdruns"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/worktreepaths"
	"github.com/handline/handline/go/scheduler/worktreepool"
)

// A run proposal: an agent proposes a shell command, and the founder's approve runs it in a window of
// the terminal host beside that agent, which is told how it ended. The window is opened by the daemon, outside the agent's sandbox.

const (
	maxRunCommand = 4000 // as shell.open's
	maxOpenRuns   = 5    // open run proposals per agent
)

// Runs is what a run proposal needs of the terminal host (termchan.Env).
type Runs interface {
	StartRun(agent, cwd, command string, block cmdruns.Block, secretFiles map[string]string) (string, error)
	CloseRun(r cmdruns.Run) error
}

// diskOf is the machine agent's folder is on: nil for this one, or why that machine cannot be reached now.
func (e *Env) diskOf(agent string) (worktreepool.Disk, string) {
	if e.Disk == nil {
		return nil, ""
	}
	return e.Disk(agent)
}

// isDir is whether path is a folder on the machine agent runs on, or why that machine could not be asked.
func (e *Env) isDir(agent, path string) (bool, string) {
	disk, why := e.diskOf(agent)
	if why != "" {
		return false, why
	}
	if disk == nil {
		return gitrun.IsDir(path), ""
	}
	info, err := disk.Path(path)
	if err != nil {
		return false, fmt.Sprintf("the machine of %s did not answer: %v", addr.Ref(agent), err)
	}
	return info.Dir, ""
}

// draftRun checks a run proposal's command and cwd and keeps them on prop, or says why not.
func (e *Env) draftRun(asker, agent string, args map[string]any, prop *Prop) string {
	if asker != agent && !actor.IsPerson(asker) {
		return fmt.Sprintf("an agent proposes its own commands: name yourself, not %s", addr.Ref(agent))
	}
	command := argStr(args, "command")
	if command == "" || len(command) > maxRunCommand || strings.ContainsRune(command, 0) {
		return fmt.Sprintf("a run needs a command (--command), 1 to %d characters with no NUL", maxRunCommand)
	}
	cwd := argStr(args, "cwd")
	if cwd == "" || strings.ContainsAny(cwd, "\x00\n\r") {
		return "a run needs the folder it runs in (--cwd)"
	}
	if !filepath.IsAbs(cwd) {
		var recorded sql.NullString
		if err := e.DB.QueryRow("SELECT worktree FROM agent_state WHERE agent = ?", agent).Scan(&recorded); err != nil && err != sql.ErrNoRows {
			return fmt.Sprintf("the worktree of %s cannot be read (%v)", agent, err)
		}
		wt := worktreepaths.RecordedPath(recorded.String)
		if disk, _ := e.diskOf(agent); disk == nil { // a folder on another machine is not on this disk to look at
			wt = worktreepaths.WorktreePath(recorded.String)
		}
		if wt == "" {
			return fmt.Sprintf("cwd %s is relative and %s has no worktree to take it from: give an absolute folder", cwd, agent)
		}
		cwd = filepath.Join(wt, cwd)
	}
	cwd = filepath.Clean(cwd)
	if isDir, why := e.isDir(agent, cwd); why != "" { // on the machine the folder is on now, which a move changes
		return why
	} else if !isDir {
		return fmt.Sprintf("cwd %s is not a folder", cwd)
	}
	open := 0
	for _, p := range e.listing() {
		if p.kind() == "run" && p.str("agent") == agent && p.str("state") == "proposed" {
			open++
		}
	}
	if open >= maxOpenRuns {
		return fmt.Sprintf("%s has %d run proposals waiting for the owner: wait for those or withdraw one", addr.Ref(agent), open)
	}
	names := slices.Sorted(maps.Keys(setOf(argList(args["secrets"]))))
	if _, missing, err := team.RunSecretFiles(e.DB, e.Home, agent, names); err != nil {
		return err.Error()
	} else if len(missing) > 0 {
		return notKeptHint(missing, command)
	}
	prop.set("set.command", jsontext.Spaced(command, false, true)) // a proposal file holds no line break
	prop.set("set.cwd", cwd)
	if len(names) > 0 {
		prop.set("set.secrets", strings.Join(names, ","))
	}
	return ""
}

func setOf(names []string) map[string]bool {
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}

// notKeptHint refuses a run naming secrets not kept for its agent's runs, with the secret proposal that asks for them; one the command
// reads as NAME_FILE is asked as a file.
func notKeptHint(missing []string, command string) string {
	ask, files := []string{"hl propose secret"}, []string{}
	for _, n := range missing {
		if strings.Contains(command, n+"_FILE") {
			files = append(files, "--file "+n)
		} else {
			ask = append(ask, n)
		}
	}
	ask = append(ask, files...)
	it := "it"
	if len(missing) > 1 {
		it = "them"
	}
	return fmt.Sprintf("not kept: %s; ask for %s first: %s --runs-only", strings.Join(missing, ", "), it, strings.Join(ask, " "))
}

// runFiles is the file of each secret a run proposal names, or why it cannot run: one the owner no longer keeps for its agent's runs only.
func (e *Env) runFiles(p *Prop) (files map[string]string, why string, err error) {
	files, missing, err := team.RunSecretFiles(e.DB, e.Home, p.str("agent"), p.runSecrets())
	if err != nil || len(missing) == 0 {
		return files, "", err
	}
	return nil, fmt.Sprintf("not kept for the runs of %s: %s; keep each in the app as a secret for runs only",
		addr.Ref(p.str("agent")), strings.Join(missing, ", ")), nil
}

// runCommand is the command and cwd a run proposal keeps.
func (p *Prop) runCommand() (command, cwd string) {
	sets := p.sets()
	if json.Unmarshal([]byte(sets["command"]), &command) != nil {
		command = sets["command"]
	}
	return command, sets["cwd"]
}

// runSecrets is the secrets a run proposal names: each is in its command's environment and nowhere else.
func (p *Prop) runSecrets() []string { return argList(p.sets()["secrets"]) }

func (p *Prop) runBlock() cmdruns.Block { return cmdruns.ProposalBlock(proposalNumber(p.id())) }

// started is whether a run proposal's command was started already: it runs once, even when that run failed.
func (e *Env) started(p *Prop) (bool, error) {
	if p.kind() != "run" {
		return false, nil
	}
	_, ok, err := cmdruns.OfProposalRun(e.DB, proposalNumber(p.id()))
	return ok, err
}

// startRun is the apply of an approved run proposal: its window is opened in its cwd. A start that fails leaves it approved with the error,
// and approving it again tries again.
func (e *Env) startRun(prop *Prop) (bool, string, error) {
	if ran, err := e.started(prop); err != nil {
		return false, "", err
	} else if ran { // a command runs once, whatever carries the apply on
		return true, "its command was started already; you are told how it ends", nil
	}
	if e.Runs == nil {
		return false, "this daemon cannot run commands (no terminal host)", nil
	}
	command, cwd := prop.runCommand()
	// read at the approve, on the machine the workspace is on then: a move since the proposal changed it
	if isDir, why := e.isDir(prop.str("agent"), cwd); why != "" {
		return false, why, nil
	} else if !isDir {
		return false, fmt.Sprintf("cwd %s is not a folder any more", cwd), nil
	}
	files, why, err := e.runFiles(prop)
	if err != nil {
		return false, err.Error(), nil
	}
	if why != "" {
		return false, why, nil
	}
	handle, err := e.Runs.StartRun(prop.str("agent"), cwd, command, prop.runBlock(), files)
	if ran, rerr := e.started(prop); err != nil && rerr == nil && ran {
		// a second approve that raced the first: that one started it, and this one leaves its record as it is
		return true, "its command was started already; you are told how it ends", nil
	}
	if err != nil {
		var re *rpc.Error
		if errors.As(err, &re) {
			return false, re.Message, nil
		}
		return false, "", err
	}
	return true, fmt.Sprintf("its command runs in window %s; you are told how it ends", handle), nil
}

// stopMethod is proposal.stop: an owner closes the window of a run proposal's running command. The run ends stopped at the next look,
// and its agent is told then.
func (e *Env) stopMethod(c *rpc.Conn, params map[string]any) (any, error) {
	prop, err := e.proposalNamed(c, params)
	if err != nil {
		return nil, err
	}
	if c.Caller.Role != "owner" {
		return nil, rpc.Refused("a proposal's command is an owner's to stop", "role", "")
	}
	if prop.kind() != "run" {
		return nil, rpc.Refused(fmt.Sprintf("proposal %s is not a run: there is no command to stop", prop.id()), "state", "")
	}
	r, ok, err := cmdruns.OfProposalRun(e.DB, proposalNumber(prop.id()))
	if err != nil {
		return nil, err
	}
	if ok && r.State != "running" { // it ended already: stopped by another device, or by itself
		return nil, rpc.SettledRefusal(rpc.Settled{Outcome: r.State, Same: r.State == "stopped", At: r.Ended})
	}
	if !ok {
		return nil, rpc.Refused(fmt.Sprintf("the command of proposal %s is not running", prop.id()), "state", "")
	}
	if e.Runs == nil {
		return nil, rpc.Refused("this daemon cannot close a window (no terminal host)", "unsupported", "")
	}
	if err := e.Runs.CloseRun(r); err != nil {
		return nil, err
	}
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": true, "said": fmt.Sprintf("proposal %s: window %s closed", prop.id(), r.Terminal)}, nil
	})
}
