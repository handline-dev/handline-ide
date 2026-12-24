package sessionrpc

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// RunningJob is one job behind an agent's prompt: its id, type ("shell", ...) and name.
type RunningJob struct{ ID, Type, Name string }

// OutputLines is how many of a shell job's last output lines agent.jobs gives, each cut to OutputWidth.
const OutputLines, OutputWidth = 5, 200

// stopAllKeys is Ctrl+X Ctrl+K, Claude Code's stop for its background work; pressed twice, the second confirms it.
const stopAllKeys = "\x18\x0b"

func registerJobs(s *rpc.Server, e *Env) {
	s.Register("agent.jobs", rpc.Method{Session: true, Handler: e.agentJobs, Read: true})
	s.Register("agent.job.stop", rpc.Method{Session: true, Handler: e.stopJob})
	s.Register("agent.jobs.stop", rpc.Method{Session: true, Handler: e.stopJobs})
}

// shellJob is a listed job with what agent.jobs and agent.job.stop read of it: its start, and a shell's output file.
type shellJob struct {
	RunningJob
	started int64
	output  string // "" for no shell, or one whose file is not recorded
	server  int    // the port of the server it runs, 0 for none
}

// jobs is the work the agent's view lists behind its prompt (AgentView.background, what its chip counts), during a turn too, less the
// shells no process writes to any more (one stopped, or ended since).
func (e *Env) jobs(agent string) ([]shellJob, error) {
	from, err := workrows.BgJobsSince(e.DB, agent)
	if err != nil {
		return nil, err
	}
	listed, err := viewJobs(e.DB, agent)
	if err != nil {
		return nil, err
	}
	var all []shellJob
	var files []string
	for _, s := range listed {
		if s.Type == "shell" && s.ID != "" {
			if s.output = db.BgJobOutput(e.DB, agent, from, s.ID); s.output != "" {
				files = append(files, s.output)
			}
		}
		all = append(all, s)
	}
	open, known := holders(files)
	out := all[:0]
	for _, s := range all {
		if s.output == "" || !known || len(open[s.output]) > 0 {
			out = append(out, s)
		}
	}
	return out, nil
}

// viewJobs is the background list of agent's stored view; none without a view.
func viewJobs(q db.Q, agent string) ([]shellJob, error) {
	var raw sql.NullString
	err := q.QueryRow("SELECT json_extract(view, '$.background') FROM agent_view WHERE agent = ?", agent).Scan(&raw)
	switch {
	case errors.Is(err, sql.ErrNoRows):
		return nil, nil
	case err != nil:
		return nil, err
	case !raw.Valid:
		return nil, nil
	}
	var listed []struct {
		Kind, ID, Label, Since string
		Server                 int
	}
	if err := json.Unmarshal([]byte(raw.String), &listed); err != nil {
		return nil, fmt.Errorf("agent view background: %w", err)
	}
	out := make([]shellJob, 0, len(listed))
	for _, j := range listed {
		s := shellJob{RunningJob: RunningJob{ID: j.ID, Type: j.Kind, Name: j.Label}, server: j.Server}
		if at, err := time.Parse(time.RFC3339, j.Since); err == nil {
			s.started = at.Unix()
		}
		out = append(out, s)
	}
	return out, nil
}

func (e *Env) agentJobs(_ *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	listed, err := e.jobs(agent)
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, j := range listed {
		if j.ID != "" {
			ids = append(ids, j.ID)
		}
	}
	details := e.jobDetails(agent, ids)
	headless := e.headlessAgent(agent)
	rows := []any{}
	for _, j := range listed {
		d := details[j.ID]
		row := map[string]any{"id": j.ID, "type": j.Type, "name": j.Name, "started": nil, "output": nil, "command": nil, "server": nil,
			"stoppable": j.stoppable(headless, d.command != "")}
		if d.started > 0 && j.Type != "shell" {
			j.started = d.started
		}
		if d.command != "" {
			row["command"] = d.command
		}
		if j.server > 0 {
			row["server"] = j.server
		}
		if j.started > 0 {
			row["started"] = j.started
		}
		if j.Type == "shell" {
			row["output"] = tailLines(j.output, OutputLines)
		}
		rows = append(rows, row)
	}
	return map[string]any{"jobs": rows, "stop_all": len(e.running(agent)) > 0}, nil
}

// tailLines is the last n lines of the file at path that are not blank, each cut to OutputWidth; none for a file it cannot read.
func tailLines(path string, n int) []string {
	out := []string{}
	if path == "" {
		return out
	}
	f, err := os.Open(path)
	if err != nil {
		return out
	}
	defer f.Close()
	end, err := f.Seek(0, io.SeekEnd)
	if err != nil {
		return out
	}
	start := max(0, end-8192)
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return out
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return out
	}
	lines := strings.Split(strings.ToValidUTF8(string(b), "�"), "\n")
	if start > 0 { // the window began inside a line
		lines = lines[1:]
	}
	for _, l := range lines {
		if l = strings.TrimRight(l, "\r"); strings.TrimSpace(l) != "" {
			out = append(out, textsafe.Cut(l, OutputWidth))
		}
	}
	return out[max(0, len(out)-n):]
}

// stopJob ends one background job of the agent's. A shell or a monitor: the process group of its own, under the agent's CLI, that writes
// the shell's output file, or whose command line holds the monitor's command. A subagent of a Chat session: asked on its stream. Its
// gates are the typing calls': the terminal lock and someone else's input hold.
func (e *Env) stopJob(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	id, _ := params["job"].(string)
	if id == "" {
		return nil, rpc.BadParam("job is the id agent.jobs gave", "job")
	}
	listed, err := e.jobs(agent)
	if err != nil {
		return nil, err
	}
	var job *shellJob
	for _, j := range listed {
		if j.ID == id {
			job = &j
			break
		}
	}
	switch {
	case job == nil:
		return nil, rpc.NotFoundError(addr.Ref(agent) + " runs no background job " + id)
	case job.Type == "shell" && job.output == "":
		return nil, rpc.Refused(job.Name+": its output file is not recorded, so its process cannot be told apart; agent.jobs.stop stops all", "state", "")
	case job.Type == "subagent" && job.ID == "":
		return nil, rpc.Refused(job.Name+": its id is not known, so it cannot be told apart; agent.jobs.stop stops all", "state", "")
	}
	output, name, kind := job.output, job.Name, job.Type
	command := e.jobDetails(agent, []string{id})[id].command
	if kind == "monitor" && command == "" {
		return nil, rpc.Refused(name+": its command is not in the session's transcript, so its process cannot be told apart", "state", "")
	}
	return e.act(c, "agent.job.stop", params, false, func(handle string) (bool, string) {
		if kind == "subagent" {
			if !e.Term.Headless(handle) {
				return false, name + " runs in a terminal session, which has no key that stops one subagent; agent.jobs.stop stops all"
			}
			if err := e.Term.StopTask(handle, id); err != nil {
				return false, name + ": " + err.Error()
			}
			return true, ""
		}
		pane := e.Term.PanePid(handle)
		if pane == 0 {
			return false, "its terminal has no process that can be read"
		}
		procs, err := processTable()
		if err != nil {
			return false, err.Error()
		}
		var group int
		if kind == "monitor" {
			group, err = monitorGroup(procs, pane, command)
		} else {
			open, known := holders([]string{output})
			if !known {
				return false, "the processes writing " + name + "'s output cannot be read here"
			}
			group, err = jobGroup(procs, pane, open[output])
		}
		if err == nil && !leads(group) { // it ended since the table was read, and its pid may be another's now
			err = errNoProcess
		}
		if err == nil {
			err = syscall.Kill(-group, syscall.SIGTERM)
		}
		if err != nil && !errors.Is(err, syscall.ESRCH) {
			return false, name + ": " + err.Error()
		}
		return true, ""
	})
}

// stoppable is whether agent.job.stop can end the job: a shell whose output file is recorded, a monitor whose command the transcript names, a subagent of a Chat session.
func (j shellJob) stoppable(headless, named bool) bool {
	switch j.Type {
	case "shell":
		return j.output != ""
	case "monitor":
		return j.ID != "" && named
	case "subagent":
		return j.ID != "" && headless
	}
	return false
}

// jobDetails reads the commands and start times of the jobs with ids from the agent's transcript; none without one.
func (e *Env) jobDetails(agent string, ids []string) map[string]jobDetail {
	if e.Transcript == nil || len(ids) == 0 {
		return nil
	}
	return transcriptDetails(e.Transcript(agent), ids)
}

// headlessAgent is whether the agent's session runs in Chat mode.
func (e *Env) headlessAgent(agent string) bool {
	handle, err := db.Terminal(e.DB, agent)
	return err == nil && handle != "" && e.Term != nil && e.Term.Headless(handle)
}

// stopJobs asks Claude Code to stop all of the agent's background work: Ctrl+X Ctrl+K, twice, as its confirm takes it. Only while
// something runs and nothing covers the prompt: unclaimed, Ctrl+K would cut the person's draft.
func (e *Env) stopJobs(c *rpc.Conn, params map[string]any) (any, error) {
	agent, err := rpc.AgentNamed(e.Home, params)
	if err != nil {
		return nil, err
	}
	if len(e.running(agent)) == 0 {
		return nil, rpc.Refused(addr.Ref(agent)+" runs nothing in the background", "state", "")
	}
	return e.act(c, "agent.jobs.stop", params, true, func(handle string) (bool, string) {
		if e.Term.Headless(handle) { // a Chat session stops its work on its stream, each piece by its id
			var ids []string
			for _, j := range e.running(agent) {
				ids = append(ids, j.ID)
			}
			switch n, err := e.Term.StopBackground(handle, ids); {
			case err != nil:
				return false, err.Error()
			case n == 0:
				return false, "its stream lists no background work"
			}
			return true, ""
		}
		if why := e.Term.ShellLeft(handle); why != "" {
			return false, why
		}
		switch e.Term.DriverName(handle) {
		case codex.Vendor:
			return false, "use /stop in Codex to stop its background terminals"
		case (claudecode.Screen{}).Name():
		default:
			return false, "this terminal has no background stop control"
		}
		for range 2 {
			if ok, out := e.Term.Send(handle, stopAllKeys, false); !ok {
				return false, textsafe.Cut(out, 200)
			}
		}
		return true, ""
	})
}

// running is what the agent's last Stop listed; none without Running.
func (e *Env) running(agent string) []RunningJob {
	if e.Running == nil {
		return nil
	}
	return e.Running(agent)
}
