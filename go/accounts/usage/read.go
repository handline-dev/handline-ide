package usage

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// Env is what reading and choosing an account depends on that is not the status files: the clock, config.yaml and the lookups other
// packages own. A nil lookup takes the default named on it; every field is replaceable for a test or a replay.
type Env struct {
	Home string
	// Now is unix seconds; nil is the wall clock.
	Now func() float64
	// Config is config.yaml as the readers see it; nil reads it from Home each time.
	Config func() Config
	// Metered is false for an account whose vendor reports no usage. nil: Metered.
	Metered func(acct string) bool
	// LoginState is whether the account has credentials; known false is a process that cannot tell. nil: team.Accounts{Home}.
	LoginState func(acct string) (loggedIn, known bool)
	// Refused is when the vendor last refused a turn on the account at a usage limit, after since; 0 for none. nil: never asks.
	Refused func(acct string, since int64) int64
	// AgentConfig is an agent's settings. nil: the roster of Home.
	AgentConfig func(agent string) (team.Config, error)
}

func (e *Env) now() float64 {
	if e.Now != nil {
		return e.Now()
	}
	return float64(time.Now().UnixNano()) / 1e9
}

// LabelOf is the account's name as a person sees it (Config.LabelOf).
func (e *Env) LabelOf(acct string) string { return e.config().LabelOf(acct) }

// NameOf is the account's name in a sentence a person or an agent reads (Config.NameOf).
func (e *Env) NameOf(acct string) string { return e.config().NameOf(acct) }

// CurrentConfig is config.yaml as the readers see it.
func (e *Env) CurrentConfig() Config { return e.config() }

func (e *Env) config() Config {
	if e.Config != nil {
		return e.Config()
	}
	return LoadConfig(e.Home)
}

func (e *Env) metered(acct string) bool {
	if e.Metered != nil {
		return e.Metered(acct)
	}
	return Metered(e.Home, acct)
}

// Metered is whether the account's vendor has limits the daemon reads: claude's, asked of its CLI, and a vendor whose CLI writes them
// into its own files. A vendor with neither refuses (fail-closed) rather than reads as quiet.
func Metered(home, acct string) bool {
	v := team.AccountVendor(home, acct)
	return v == team.DefaultVendor || team.CheckVendor(v) != nil || team.LocalLimits(v) // no driver is left to the login check, which refuses it
}

func (e *Env) loginState(acct string) (bool, bool) {
	if e.LoginState != nil {
		return e.LoginState(acct)
	}
	return team.Accounts{Home: e.Home}.LoginState(acct)
}

func (e *Env) agentConfig(agent string) (team.Config, error) {
	if e.AgentConfig != nil {
		return e.AgentConfig(agent)
	}
	return team.NewRoster(e.Home).Read(agent)
}

// asInt64 is a JSON number cut to a whole number, nil for anything else (a bool, a string, NaN). asPct, in usage.go, is the same
// for a usage percentage, which rounds up.
func asInt64(v any) *int64 {
	n, ok := v.(json.Number)
	if !ok {
		if f, isF := v.(float64); isF && !math.IsNaN(f) && !math.IsInf(f, 0) {
			i := int64(f)
			return &i
		}
		return nil
	}
	f, err := n.Float64()
	if err != nil || math.IsNaN(f) || math.IsInf(f, 0) {
		return nil
	}
	i := int64(f)
	return &i
}

func acctWindowOf(e map[string]any) AcctWindow {
	pct := asPct(e["used_percent"])
	readable := e["readable"] != false && (e["used_percent"] == nil || pct != nil)
	minutes, _ := isInt(e["minutes"])
	var reset int64
	if r := asInt64(e["resets_at"]); r != nil {
		reset = *r
	}
	var start int64
	if s := asInt64(e["started_at"]); s != nil {
		start = *s
	}
	return AcctWindow{Start: start, Minutes: minutes, Pct: pct, Reset: reset, At: asInt64(e["observed_at"]), Carried: e["carried"] == true,
		Lost: e["lost"] == true, Readable: readable}
}

// WindowsOf is the shortest and the longest window a record holds. A vendor with one window has no longest; a
// record with none has no shortest either, and that reads as unreadable, never as a quiet window.
func WindowsOf(raw map[string]any) (short, long AcctWindow) {
	got := entries(raw)
	long = AcctWindow{Readable: true}
	if len(got) == 0 {
		return AcctWindow{}, long
	}
	short = acctWindowOf(got[0])
	if len(got) > 1 {
		long = acctWindowOf(got[len(got)-1])
	}
	return short, long
}

// modelWindowsOf is the record's windows kept for one model family.
func modelWindowsOf(raw map[string]any) []AcctWindow {
	list, _ := raw["model_windows"].([]any)
	var out []AcctWindow
	for _, e := range list {
		m, _ := e.(map[string]any)
		name, _ := m["name"].(string)
		if _, ok := isInt(m["minutes"]); !ok || name == "" {
			continue
		}
		w := acctWindowOf(m)
		w.Name = name
		out = append(out, w)
	}
	return out
}

// ForModel is the reading as it applies to an agent running model: where the account keeps a weekly window of the model's own family
// that is trusted and fuller than the account's week, that window stands as its longest, so its wall and its reset are the ones the
// agent meets. It only ever adds a wall: a model window with room never makes an unknown week known.
func (s *AccountStatus) ForModel(model string) *AccountStatus {
	family, _, _ := strings.Cut(Family(model), "[")
	if family == "" {
		return s
	}
	for _, w := range s.Models {
		if !strings.EqualFold(w.Name, family) {
			continue
		}
		as := *s
		as.Long = w
		p, week := as.LongTrusted(), s.LongTrusted()
		if p != nil && (week == nil && *p >= LongBlock || week != nil && *p > *week) {
			s.Long = w
		}
		return s
	}
	return s
}

// ReadAs is the account's reading as it applies to agent: ForModel of the model its settings name.
func (e *Env) ReadAs(acct, agent string) *AccountStatus {
	return e.Read(acct).ForModel(e.modelOf(agent))
}

// modelOf is the model agent's settings name, "" for none or unreadable settings.
func (e *Env) modelOf(agent string) string {
	if agent == "" {
		return ""
	}
	cfg, err := e.agentConfig(agent)
	if err != nil {
		return ""
	}
	_, model, _ := team.Parts(cfg)
	return model
}

// Read is the reading of an account's own status file, with the turn refused at a limit since (AccountStatus.RefusedAt).
func (e *Env) Read(acct string) *AccountStatus {
	st := e.ReadFile(acct, paths.StatusFile(e.Home, acct))
	if e.Refused != nil && !st.Unmetered {
		since := int64(e.now()) - StaleAfterS
		if st.Short.At != nil {
			since = *st.Short.At
		}
		// Figures a vendor's own file keeps are as old as when it wrote them, however lately they were read.
		if said := asInt64(st.Raw["said_at"]); said != nil {
			since = min(since, *said)
		}
		since = max(since, int64(e.now())-WeekS) // no window outlasts a week: older refusals hold nothing, and are not read
		st.RefusedAt = e.Refused(acct, since)
	}
	return st
}

// ReadFile is the account's reading from a given status file.
func (e *Env) ReadFile(acct, path string) *AccountStatus {
	st := &AccountStatus{Account: acct, Clock: e.now, Short: AcctWindow{Readable: true}, Long: AcctWindow{Readable: true}}
	cfg := e.config()
	st.WeekLine = WeekLineOf(cfg)
	if end, ok := cfg.EndOf(acct); ok {
		st.SubEnd = float64(end.Unix())
	}
	if !e.metered(acct) {
		st.Unmetered = true
		return st
	}
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return st
	}
	st.Exists = true
	if err != nil {
		st.Error = err.Error()
		return st
	}
	var v any
	if err := decodeNumbers(b, &v); err != nil {
		st.Error = err.Error()
		return st
	}
	raw, ok := v.(map[string]any)
	if !ok {
		st.Error = "top level is not an object"
		return st
	}
	st.Raw = raw
	st.Short, st.Long = WindowsOf(raw)
	st.Models = modelWindowsOf(raw)
	st.CtxPct = asPct(raw["ctx_pct"])
	if size := asInt64(raw["ctx_size"]); size != nil {
		st.CtxSize = max(0, *size)
	}
	// The snapshot's own field is the raw usage breakdown, not a total: its counts summed, nil when nothing was written,
	// never 0. A bare number is read as it is.
	if m, isMap := raw["ctx_used"].(map[string]any); isMap {
		var total int64
		for _, x := range m {
			if n, isNum := isInt(x); isNum {
				total += int64(n)
			}
		}
		st.CtxUsed = &total
	} else {
		st.CtxUsed = asInt64(raw["ctx_used"])
	}
	st.CollectedAt = asInt64(raw["collected_at"])
	st.Extra = ExtraOf(raw["extra"])
	st.SessionID, _ = raw["session_id"].(string)
	st.Transcript, _ = raw["transcript_path"].(string)
	st.ModelID, _ = raw["model_id"].(string)
	if f, isNum := num(raw["cost_usd"]); isNum {
		st.CostUSD = &f
	}
	return st
}

func decodeNumbers(b []byte, v *any) error {
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	if err := d.Decode(v); err != nil {
		return err
	}
	if d.More() {
		return errTrailing
	}
	return nil
}

type readError string

func (e readError) Error() string { return string(e) }

const errTrailing = readError("Extra data after the top-level value")

// ReadForAgent is usage as it applies to one agent: rate limits come from the account, context from the agent's own session file. An
// agent on no account has run nothing, so nothing about it is known. An own snapshot that is missing, unreadable or stale leaves the
// context and session unknown, not borrowed from whichever other agent last wrote the account file.
func (e *Env) ReadForAgent(agent, account string) *AccountStatus {
	if account == "" {
		return &AccountStatus{Clock: e.now, Short: AcctWindow{Readable: true}, Long: AcctWindow{Readable: true}}
	}
	st := e.ReadAs(account, agent)
	own := e.ReadFile(account, paths.AgentStatusFile(e.Home, agent))
	if _, err := os.Stat(paths.AgentStatusFile(e.Home, agent)); err != nil || own.Error != "" || own.Stale() {
		st.CtxPct, st.CtxUsed, st.SessionID, st.Transcript, st.ModelID = nil, nil, "", "", ""
		st.CtxSize = 0
		return st
	}
	st.CtxPct, st.CtxUsed, st.SessionID, st.Transcript, st.ModelID = own.CtxPct, own.CtxUsed, own.SessionID, own.Transcript, own.ModelID
	st.CtxSize = own.CtxSize
	st.ownContext = true
	return st
}

// ReportedAccount is the account this agent's own session last rendered its status line under, "" when nothing fresh says. A stale
// snapshot belongs to whichever account was current when the session stopped, not to now.
func (e *Env) ReportedAccount(agent string) string {
	f := paths.AgentStatusFile(e.Home, agent)
	if _, err := os.Stat(f); err != nil {
		return ""
	}
	st := e.ReadFile("", f)
	if st.Error != "" || st.Stale() {
		return ""
	}
	acct, _ := st.Raw["account"].(string)
	return acct
}
