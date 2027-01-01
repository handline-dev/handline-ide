package codex

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/verdict"
)

var (
	_ agent.LocalMeter        = Account{}
	_ agent.HooklessTurns     = Account{}
	_ agent.OneAccountPerSeat = Account{}
)

// OneAccountPerSeat: OpenAI's terms forbid "rotating accounts, or otherwise bypassing usage limits", so a session on a limit waits there.
func (Account) OneAccountPerSeat() bool { return true }

// Limits is the rate_limits of the last token_count event in the account's newest rollout: codex writes the vendor's figures there after
// every reply. A resume appends to the rollout it began in, under the day it began, so the newest is by time written, not by folder.
func (Account) Limits(configDir string) (agent.Limits, bool) {
	newest := newestRollout(configDir)
	if newest == "" {
		return agent.Limits{}, false
	}
	var out agent.Limits
	found := lastLine(newest, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"token_count"`)) {
			return false
		}
		var rec struct {
			Timestamp time.Time `json:"timestamp"`
			Type      string    `json:"type"`
			Payload   struct {
				Type       string      `json:"type"`
				RateLimits *rateLimits `json:"rate_limits"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &rec) != nil || rec.Type != "event_msg" || rec.Payload.Type != "token_count" || rec.Payload.RateLimits == nil {
			return false
		}
		r := rec.Payload.RateLimits
		out = agent.Limits{At: rec.Timestamp.Unix(), Plan: r.PlanType}
		if r.ReachedType != nil {
			out.Reached = *r.ReachedType
		}
		for _, w := range []*rateWindow{r.Primary, r.Secondary} {
			if w != nil && w.WindowMinutes > 0 {
				out.Windows = append(out.Windows, agent.LimitWindow{Minutes: w.WindowMinutes, Pct: w.UsedPercent, Reset: w.ResetsAt})
			}
		}
		return len(out.Windows) > 0
	})
	return out, found
}

type rateLimits struct {
	Primary     *rateWindow `json:"primary"`
	Secondary   *rateWindow `json:"secondary"`
	ReachedType *string     `json:"rate_limit_reached_type"`
	PlanType    string      `json:"plan_type"`
}

type rateWindow struct {
	UsedPercent   float64 `json:"used_percent"`
	WindowMinutes int     `json:"window_minutes"`
	ResetsAt      int64   `json:"resets_at"`
}

// FailedTurn is the transcript's last turn when it ended on an error: its task_complete carries it. Such a turn fires no Stop hook.
func (Account) FailedTurn(transcript string) (agent.FailedTurn, bool) {
	var turn agent.FailedTurn
	var hit bool
	lastLine(transcript, func(line []byte) bool {
		if !bytes.Contains(line, []byte(`"task_complete"`)) {
			return false
		}
		var rec struct {
			Timestamp time.Time `json:"timestamp"`
			Type      string    `json:"type"`
			Payload   struct {
				Type        string `json:"type"`
				TurnID      string `json:"turn_id"`
				CompletedAt int64  `json:"completed_at"`
				Error       *struct {
					Message string          `json:"message"`
					Info    json.RawMessage `json:"codex_error_info"`
				} `json:"error"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &rec) != nil || rec.Type != "event_msg" || rec.Payload.Type != "task_complete" {
			return false
		}
		if e := rec.Payload.Error; e != nil && rec.Payload.TurnID != "" {
			at := rec.Payload.CompletedAt
			if at == 0 {
				at = rec.Timestamp.Unix()
			}
			turn, hit = agent.FailedTurn{TurnID: rec.Payload.TurnID, At: at, Why: e.Message}, true
			turn.Error, turn.MayPass = errorName(e.Info)
			if turn.Error == "server_error" && strings.Contains(e.Message, unreadableAuth) {
				turn.Error, turn.MayPass = "authentication_failed", false
			}
		}
		return true
	})
	return turn, hit
}

// errorName is a codex_error_info as a StopFailure names it, and whether another try may pass it. The info is a word, or for a
// failed request an object naming the HTTP status. A word not known here may pass.
func errorName(info json.RawMessage) (name string, mayPass bool) {
	var word string
	if json.Unmarshal(info, &word) != nil {
		var failed map[string]struct {
			Status int `json:"http_status_code"`
		}
		if json.Unmarshal(info, &failed) == nil {
			for _, f := range failed {
				if f.Status == http.StatusUnauthorized {
					word = "unauthorized"
				}
			}
		}
	}
	switch word {
	case "usage_limit_exceeded":
		return "rate_limit", false
	case "model_not_found":
		return verdict.ModelNotFound, false
	case "unauthorized":
		return "authentication_failed", false
	case "server_overloaded":
		return "overloaded", true
	}
	return "server_error", true
}

// Transcript is the rollout of session sessionID under configDir: codex names the file for the session.
func (Account) Transcript(configDir, sessionID string) string {
	if sessionID == "" || strings.ContainsAny(sessionID, "/*?[\\") {
		return ""
	}
	return agent.FindTranscriptPath(configDir, sessionID, sessionRolloutPattern(sessionID), agent.FirstTranscript)
}

func sessionRolloutPattern(sessionID string) string {
	return filepath.Join("sessions", "*", "*", "*", "rollout-*-"+sessionID+".jsonl")
}

// newestRollout is the rollout under configDir written last, "" when there is none.
func newestRollout(configDir string) string {
	matches, _ := filepath.Glob(filepath.Join(configDir, "sessions", "*", "*", "*", "rollout-*.jsonl"))
	best, at := "", time.Time{}
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.ModTime().After(at) {
			best, at = m, fi.ModTime()
		}
	}
	return best
}

// tailStart and tailMax are the first tail of a rollout read for its last matching line, and the most read: a turn's tool list alone is a
// line of tens of kilobytes.
const (
	tailStart = 256 << 10
	tailMax   = 16 << 20
)

// lastLine walks path's whole lines from the end until match takes one, reading a longer tail when the one read holds none; false when no
// line matched.
func lastLine(path string, match func(line []byte) bool) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return false
	}
	size := fi.Size()
	for n := int64(tailStart); ; n *= 4 {
		off := max(0, size-n)
		buf := make([]byte, size-off)
		if _, err := f.ReadAt(buf, off); err != nil && err != io.EOF {
			return false
		}
		if off > 0 { // the first line may be cut: whole lines start after the first break
			i := bytes.IndexByte(buf, '\n')
			if i < 0 {
				buf = nil
			} else {
				buf = buf[i+1:]
			}
		}
		lines := bytes.Split(bytes.TrimRight(buf, "\n"), []byte("\n"))
		for i := len(lines) - 1; i >= 0; i-- {
			if len(lines[i]) > 0 && match(lines[i]) {
				return true
			}
		}
		if off == 0 || n >= tailMax {
			return false
		}
	}
}
