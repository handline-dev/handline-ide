// Package usagepoll asks accounts where they stand and keeps their readings fresh.
// The daemon reads no credential: a short-lived CLI process asks with its own login (the get_usage control request), and a dead token is
// earned back with one real turn on the same kind of process.
package usagepoll

import (
	"context"
	"fmt"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/handline/handline/go/accounts/claudecli"
	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
)

const (
	FiveHourMinutes = 300
	SevenDayMinutes = 10080
	// TurnTimeout is how long the one real turn of a recovery may take.
	TurnTimeout = 180 * time.Second
	openTimeout = 60 * time.Second
	askTimeout  = 60 * time.Second
)

// CLI is the part of a structured session the meter uses.
type CLI interface {
	GetUsage(ctx context.Context) (map[string]any, error)
	Send(text string) error
	Close() error
}

// OpenFunc starts a CLI. The default is claudecli.Open.
type OpenFunc func(ctx context.Context, l claudecli.Launch, h claudecli.Handlers) (CLI, error)

// Meter asks a CLI process, one per question.
type Meter struct {
	Home string
	// Claude is the CLI's path.
	Claude string
	// Env are NAME=value pairs set on every process it starts.
	Env  []string
	Open OpenFunc
	Now  func() time.Time
}

func (m *Meter) open(ctx context.Context, l claudecli.Launch, h claudecli.Handlers) (CLI, error) {
	if m.Open != nil {
		return m.Open(ctx, l, h)
	}
	return claudecli.Open(ctx, l, h, openTimeout)
}

func (m *Meter) now() time.Time {
	if m.Now != nil {
		return m.Now()
	}
	return time.Now()
}

// launch is the process for a question with no session in it: an empty working directory, and only project settings, so the account's
// hooks (which report to the daemon as an agent) and allow rules do not run in it. The login is not in settings.json.
func (m *Meter) launch(acct string) (l claudecli.Launch, cleanup func(), err error) {
	dir, err := team.AccountConfigDir(m.Home, acct)
	if err != nil {
		return l, nil, err
	}
	cwd, err := os.MkdirTemp("", "usage-")
	if err != nil {
		return l, nil, err
	}
	claude := m.Claude
	if claude == "" {
		claude, _ = exec.LookPath("claude")
	}
	return claudecli.Launch{Path: claude, Cwd: cwd, ConfigDir: dir, Args: []string{"--setting-sources", "project"}, Env: m.Env},
		func() { os.RemoveAll(cwd) }, nil
}

// Read asks the account's CLI for its plan limits. A nil reading is "could not look", never "nothing spent"; authFailed is true when the
// CLI said its login was refused, the one failure recovery needs to tell from a timeout.
func (m *Meter) Read(ctx context.Context, acct string) (r *usage.Reading, authFailed bool) {
	if m.Local(acct) {
		return m.localReading(acct), false
	}
	l, cleanup, err := m.launch(acct)
	if err != nil {
		return nil, false
	}
	defer cleanup()
	c, cancel := context.WithTimeout(ctx, askTimeout+openTimeout)
	defer cancel()
	s, err := m.open(c, l, claudecli.Handlers{})
	if err != nil {
		return nil, refused(err)
	}
	defer s.Close()
	ctx2, cancel2 := context.WithTimeout(c, askTimeout)
	defer cancel2()
	resp, err := s.GetUsage(ctx2)
	if err != nil {
		return nil, refused(err)
	}
	r, err = parseUsage(acct, resp, m.now().Unix())
	if err != nil {
		return nil, refused(err)
	}
	return r, false
}

// Local is whether the account's vendor keeps its limits in the CLI's own files on this machine (team.LocalLimits): reading it starts no
// process, and a nil reading is no turn taken here yet.
func (m *Meter) Local(acct string) bool {
	v := team.AccountVendor(m.Home, acct)
	return v != team.DefaultVendor && team.LocalLimits(v)
}

// localReading is the limits the account's CLI wrote into its own files after its last turn here, nil when none are there yet. It stands
// as of now: the figures move only with a turn, and the turn writes the next ones. One taken on another machine is written there, so the
// reading says when its figures were given, and the newest stand (usage.Record). A plan with no 5-hour limit (a codex Pro plan, whose one
// window is its week) carries an empty 5-hour window first, as claude's answer for an Ultra does, so its week reads as its longest and
// the 5-hour one as none on this plan, not as unread.
func (m *Meter) localReading(acct string) *usage.Reading {
	l, ok := team.AccountLimits(m.Home, acct)
	if !ok {
		return nil
	}
	now := m.now().Unix()
	r := &usage.Reading{Account: acct, At: now, Said: min(l.At, now), Plan: l.Plan}
	if len(l.Windows) == 1 && l.Windows[0].Minutes > FiveHourMinutes && usage.CodexWeekOnly(l.Plan) {
		r.Windows = append(r.Windows, usage.ReadingWindow{Minutes: FiveHourMinutes})
	}
	for _, w := range l.Windows {
		r.Windows = append(r.Windows, usage.ReadingWindow{Minutes: w.Minutes, Pct: pctOf(w.Pct), Reset: w.Reset})
	}
	r.Windows = usage.RolledOver(r.Windows, now)
	return r
}

// refused is whether the CLI's own words say its login was refused.
func refused(err error) bool {
	s := strings.ToLower(err.Error())
	for _, w := range []string{"401", "403", "unauthorized", "forbidden"} {
		if strings.Contains(s, w) {
			return true
		}
	}
	return false
}

// RunModel spends one real turn on the account: the one thing that makes the CLI renew the token it is about to
// spend. ok is whether the turn completed without an error; errType is the error the CLI named on the turn's reply (oauth_org_not_allowed,
// authentication_failed...), "" when it named none.
func (m *Meter) RunModel(ctx context.Context, acct, prompt, model string) (ok bool, out, errType string) {
	l, cleanup, err := m.launch(acct)
	if err != nil {
		return false, err.Error(), ""
	}
	defer cleanup()
	l.Model = model
	done := make(chan map[string]any, 1)
	named := make(chan string, 1)
	c, cancel := context.WithTimeout(ctx, TurnTimeout)
	defer cancel()
	s, err := m.open(c, l, claudecli.Handlers{OnEvent: func(ev map[string]any) {
		if e, _ := ev["error"].(string); e != "" && ev["type"] == "assistant" {
			select {
			case named <- e:
			default:
			}
		}
		if ev["type"] == "result" {
			select {
			case done <- ev:
			default:
			}
		}
	}})
	if err != nil {
		return false, err.Error(), ""
	}
	defer s.Close()
	if err := s.Send(prompt); err != nil {
		return false, err.Error(), ""
	}
	select {
	case ev := <-done:
		text, _ := ev["result"].(string)
		if bad, _ := ev["is_error"].(bool); bad {
			select {
			case errType = <-named:
			default:
			}
			return false, oneLine(text), errType
		}
		return true, strings.TrimSpace(text), ""
	case <-c.Done():
		return false, fmt.Sprintf("the turn timed out after %ds", int(TurnTimeout.Seconds())), ""
	}
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 500 {
		s = s[:500]
	}
	return s
}

// parseUsage reads a get_usage answer. The two windows are the plan's five-hour and seven-day limits. No limits, or no figure in any
// window, is no reading: an account is never read as quiet because the answer was empty.
func parseUsage(acct string, resp map[string]any, at int64) (*usage.Reading, error) {
	if avail, _ := resp["rate_limits_available"].(bool); !avail {
		return nil, fmt.Errorf("the plan limits were not available")
	}
	limits, _ := resp["rate_limits"].(map[string]any)
	if limits == nil {
		return nil, fmt.Errorf("the answer has no rate_limits")
	}
	r := &usage.Reading{Account: acct, At: at}
	any_ := false
	for _, w := range []struct {
		key     string
		minutes int
	}{{"five_hour", FiveHourMinutes}, {"seven_day", SevenDayMinutes}} {
		m, _ := limits[w.key].(map[string]any)
		rw := usage.ReadingWindow{Minutes: w.minutes}
		if rw.Pct = pctOf(m["utilization"]); rw.Pct != nil {
			any_ = true
		}
		reset, err := resetOf(m["resets_at"])
		if err != nil {
			return nil, fmt.Errorf("%s: %w", w.key, err)
		}
		rw.Reset = reset
		r.Windows = append(r.Windows, rw)
	}
	if !any_ {
		return nil, fmt.Errorf("the answer has no figure in either window")
	}
	r.Extra = extraOf(limits["extra_usage"])
	r.Models = modelsOf(limits["model_scoped"])
	return r, nil
}

// modelsOf reads rate_limits.model_scoped by allowlist: each model family's weekly window, its name, figure and reset. Absent is
// nil (nothing known); an entry with no name or an unreadable reset is left out.
func modelsOf(v any) []usage.ModelWindow {
	list, ok := v.([]any)
	if !ok {
		return nil
	}
	out := []usage.ModelWindow{}
	for _, e := range list {
		m, _ := e.(map[string]any)
		name, _ := m["display_name"].(string)
		reset, err := resetOf(m["resets_at"])
		if strings.TrimSpace(name) == "" || err != nil {
			continue
		}
		out = append(out, usage.ModelWindow{Name: strings.TrimSpace(name),
			ReadingWindow: usage.ReadingWindow{Minutes: SevenDayMinutes, Pct: pctOf(m["utilization"]), Reset: reset}})
	}
	return out
}

// pctOf is a utilization as a whole percent held to 0-100, nil when it is no number.
func pctOf(v any) *int {
	f, ok := v.(float64)
	if !ok || math.IsNaN(f) {
		return nil
	}
	p := int(math.Max(0, math.Min(100, math.Floor(f+0.5))))
	return &p
}

// extraOf reads rate_limits.extra_usage by allowlist: on, the monthly cap, spent this billing month and the currency. Amounts come in
// minor units of the currency (cents), decimal_places of them when named, else 2. No object is unknown (nil), never zero.
func extraOf(v any) *usage.Extra {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	places := 2.0
	if d, ok := m["decimal_places"].(float64); ok && d >= 0 && d <= 6 && d == math.Trunc(d) {
		places = d
	}
	unit := math.Pow(10, places)
	amount := func(key string) *float64 {
		f, ok := m[key].(float64)
		if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 {
			return nil
		}
		f /= unit
		return &f
	}
	on, _ := m["is_enabled"].(bool)
	cur, _ := m["currency"].(string)
	return &usage.Extra{On: on, Cap: amount("monthly_limit"), Spent: amount("used_credits"), Currency: cur}
}

// resetOf is a window's resets_at as a unix second. Absent is 0: a window nothing has been spent in names no reset. A value that is
// there and unreadable is an error, not an untouched window.
func resetOf(v any) (int64, error) {
	switch x := v.(type) {
	case nil:
		return 0, nil
	case string:
		if strings.TrimSpace(x) == "" {
			return 0, nil
		}
		t, err := time.Parse(time.RFC3339Nano, x)
		if err != nil {
			return 0, fmt.Errorf("resets_at %q is not a time", x)
		}
		return t.Unix(), nil
	case float64:
		if x > 1e12 { // milliseconds
			x /= 1000
		}
		return int64(x), nil
	}
	return 0, fmt.Errorf("resets_at has type %T", v)
}
