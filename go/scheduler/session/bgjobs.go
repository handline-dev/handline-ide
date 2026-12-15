package session

import (
	"encoding/json"
	"io"
	"os"
	"regexp"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/workrows"
	"github.com/handline/handline/go/kit/jsontext"
)

// Which background commands an agent has running, and for how long. The footer says only how many ("2 shells"). The Bash hook,
// after a call made with run_in_background, has the command; Claude writes each job's output to <session>/tasks/<id>.output and
// ends it with "[exited with code N]". Note records the command when the call returns; Running is what is still going: started
// since the footer last showed none, no exit line in its output, and no more of them than the footer counts (a job that was
// killed leaves no exit line).

// BackgroundKind is the event Note writes.
const BackgroundKind = db.BackgroundStartedKind

// CommandWidth is how much of a job's command Line shows.
const CommandWidth = 100

const exitMark = "[exited with code"

var (
	outputRE = regexp.MustCompile(`(/[^\s"'\\]+/tasks/([A-Za-z0-9]+)\.output)`)
	idRE     = regexp.MustCompile(`(?:backgroundTaskId|shellId|bash_id|task_id)"\s*:\s*"([A-Za-z0-9]+)"|ID:\s*([A-Za-z0-9]+)`)
	countRE  = regexp.MustCompile(`\d+`)
)

// NoteBackground records a Bash call that started something in the background. Every tool call runs this, so a call that is not
// one returns before anything is opened.
func (e *Env) NoteBackground(agent string, raw map[string]any) error {
	in, _ := raw["tool_input"].(map[string]any)
	if name, _ := raw["tool_name"].(string); name != "Bash" || in == nil || in["run_in_background"] != true {
		return nil
	}
	var text string
	if s, ok := raw["tool_response"].(string); ok {
		text = s
	} else {
		text = jsontext.Spaced(raw["tool_response"], false, false)
	}
	var job, output any
	if m := outputRE.FindStringSubmatch(text); m != nil {
		output, job = m[1], m[2]
	} else if m := idRE.FindStringSubmatch(text); m != nil {
		job = m[1]
		if m[1] == "" {
			job = m[2]
		}
	}
	command, _ := in["command"].(string)
	description, _ := in["description"].(string)
	return e.AddEvent(agent, BackgroundKind, map[string]any{"command": command, "description": description, "job": job, "output": output,
		"tool_use_id": raw["tool_use_id"], "session": raw["session_id"]})
}

// FooterCount is how many things the footer says are running: "2 shells, 1 monitor" is 3.
func FooterCount(text string) int {
	n := 0
	for _, d := range countRE.FindAllString(text, -1) {
		v := 0
		for _, c := range d {
			v = v*10 + int(c-'0')
		}
		n += v
	}
	return n
}

func ended(output string) bool {
	_, ok := endedAt(output)
	return ok
}

// endedAt is when a background job's output was last written, epoch seconds, once it ends with the exit line; ok false before.
func endedAt(output string) (int64, bool) {
	if output == "" {
		return 0, false
	}
	f, err := os.Open(output)
	if err != nil {
		return 0, false
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return 0, false
	}
	if _, err := f.Seek(max(0, info.Size()-200), io.SeekStart); err != nil {
		return 0, false
	}
	b, err := io.ReadAll(f)
	if err != nil || !strings.Contains(strings.ToValidUTF8(string(b), "\ufffd"), exitMark) {
		return 0, false
	}
	return info.ModTime().Unix(), true
}

// BgJob is a recorded background command.
type BgJob struct {
	Command     string
	Description string // the Bash call's own, "" when it gave none
	Started     int64
	Job         string // "" when the call named none
	ToolUseID   string // the Bash call's, "" for one recorded before it was kept
}

// RunningJobs is the recorded jobs still going, oldest first; with count above zero, only the last count of them.
func (e *Env) RunningJobs(agent string, count int) ([]BgJob, error) {
	since, err := workrows.BgJobsSince(e.DB, agent)
	if err != nil {
		return nil, err
	}
	rows, err := e.DB.Query("SELECT ts, payload FROM events WHERE agent = ? AND kind = ? AND ts >= ? ORDER BY id", agent, BackgroundKind, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var jobs []BgJob
	for rows.Next() {
		var ts int64
		var payload *string
		if err := rows.Scan(&ts, &payload); err != nil {
			return nil, err
		}
		p := map[string]any{}
		if payload != nil && *payload != "" {
			if json.Unmarshal([]byte(*payload), &p) != nil {
				p = map[string]any{}
			}
		}
		out, _ := p["output"].(string)
		if ended(out) {
			continue
		}
		cmd, _ := p["command"].(string)
		desc, _ := p["description"].(string)
		job, _ := p["job"].(string)
		use, _ := p["tool_use_id"].(string)
		jobs = append(jobs, BgJob{Command: cmd, Description: desc, Started: ts, Job: job, ToolUseID: use})
	}
	if count > 0 && len(jobs) > count {
		jobs = jobs[len(jobs)-count:]
	}
	return jobs, rows.Err()
}

// BackgroundShells are agent's background shells while has (its footer reports work): the last as many of the recorded jobs as the
// footer counts.
func (e *Env) BackgroundShells(agent string, has bool) ([]BgJob, error) {
	if !has {
		return nil, nil
	}
	count, err := db.Cursor(e.DB, "bgcount:"+agent)
	if err != nil {
		return nil, err
	}
	return e.RunningJobs(agent, int(count))
}

// Label is what the job is in one line, cut to CommandWidth: its description, else its command.
func (j BgJob) Label() string {
	s := j.Description
	if strings.TrimSpace(s) == "" {
		s = j.Command
	}
	return CutLine(s, CommandWidth)
}

// CutLine is s on one line, at most n runes, an ellipsis ending one that was cut.
func CutLine(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	if r := []rune(s); len(r) > n {
		s = string(r[:n-1]) + "…"
	}
	return s
}
