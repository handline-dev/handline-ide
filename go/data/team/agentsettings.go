package team

import (
	"database/sql"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// An agent's own fields as the agent detail reads them, and the one write of one of them (SetField), which setting.set and a settings
// step of a team diff take.

var (
	// SessionModes are how an agent's sessions run: in a terminal, or headless with the chat as their only view.
	SessionModes = []string{"terminal", "chat"}
	BrowserModes = []string{"off", "chrome"}
)

// Nothing is said when a change is already so.
const Nothing = "nothing to change"

// Settings is one agent's configuration as the settings tab shows it.
type Settings map[string]string

// SettingsOf is what the agent file says, the session mode, mode and effort a session starts with (<key>_in_force), and the account the
// session is on. modelID is the model the account's status reports ("" when none).
func (r *Roster) SettingsOf(db *sql.DB, agent, modelID string) (Settings, error) {
	cfg, err := r.Read(agent)
	if err != nil {
		return nil, err
	}
	account, err := CurrentAccount(db, agent)
	if err != nil {
		return nil, err
	}
	onOff := func(b bool) string {
		if b {
			return "on"
		}
		return "off"
	}
	enabled := true
	if v, has := cfg["enabled"]; has {
		enabled = truthy(v)
	}
	vendor, model, effort := Parts(cfg)
	inForce, err := r.SessionModeOf(agent, cfg)
	if err != nil {
		return nil, err
	}
	held, err := r.HeldOf(agent)
	if err != nil {
		return nil, err
	}
	return Settings{"model_id": modelID, "session_account": account,
		"vendor": vendor, "enabled": strconv.FormatBool(enabled), "model": model, "effort": effort,
		"effort_in_force": r.LaunchEffort(vendor, cfg), "mode_in_force": held.CapMode(r.ModeOf(agent, cfg)),
		"repo":    orDefault(cfg, "repo", ""),
		"sandbox": onOff(r.SandboxOn(agent, cfg)), "sandbox_allow": SandboxAllowText(SandboxEntries(cfg)),
		"session_mode": SessionMode(cfg), "session_mode_in_force": inForce, "mode": r.ModeOf(agent, cfg), "browser": BrowserMode(cfg),
		"context_k": strconv.FormatInt(ContextTokensOf(cfg)/1000, 10), "look": lookText(cfg)}, nil
}

// lookText is the agent's look as the form's text, "" before the daemon gave it one.
func lookText(cfg Config) string {
	text, _ := cfg["look"].(string)
	return text
}

// SetField writes one of the agent's own fields (the registry's field settings) through Register, which keeps every other field as
// it is: value is the field's value as setting.set takes it (text, a bool, a whole number), nil for look and mode to have
// none of its own. why is a value refused, so nothing is written that the agent file would refuse to load again. A running session
// is not restarted. A model sets the agent's tool with it (ModelTool), and its effort when the model does not take the one it has.
func (r *Roster) SetField(agent, key string, value any) (why string, err error) {
	if why := FieldProblem(key, value); why != "" {
		return why, nil
	}
	text, _ := value.(string)
	on, _ := value.(bool)
	n, _ := wholeNumber(value)
	var o RegisterOpts
	switch key {
	case "model":
		// The tool goes with the model, in this one write: a model of the other tool moves the agent to it, with an effort the model takes.
		m := strings.TrimSpace(text)
		cfg, err := r.Read(agent)
		if err != nil {
			return "", err
		}
		own, _, effort := Parts(cfg)
		vendor, model, ok := ModelTool(ToolModels(r.Home), own, m)
		if !ok {
			return NoToolOf(m), nil
		}
		o.Model, o.Vendor = strp(m), strp(vendor)
		if e := EffortFor(r.Home, vendor, model, effort); e != effort {
			o.Effort = strp(e)
		}
		if vendor != own {
			pin, write, err := r.PinOnTool(agent, vendor)
			if err != nil {
				return "", err
			}
			if write {
				o.Account = strp(pin)
			}
		}
	case "effort":
		if why := r.effortProblem(agent, text); why != "" {
			return why, nil
		}
		o.Effort = strp(text)
	case "mode":
		if value == nil { // none of its own, under any mode_max
			return "", r.SetKeys(agent, []yamlcompat.Pair{{Key: key, Val: nil}})
		}
		o.Mode = strp(text)
	case "repo":
		o.Repo = strings.TrimSpace(text)
	case "session_mode":
		o.SessionMode = strp(text)
	case "sandbox":
		o.Sandbox = &on
	case "sandbox_allow":
		o.SandboxAllow = strp(NormalSandboxAllow(text))
	case "context_k":
		tokens := n * 1000
		o.ContextTokens = &tokens
	case "browser":
		cfg, err := r.Read(agent)
		if err != nil {
			return "", err
		}
		chrome := text == "chrome"
		mcp, err := BrowserMCPConfig(cfg, text)
		if err != nil {
			return err.Error(), nil
		}
		o.Chrome, o.MCPConfig = &chrome, &mcp
	case "look":
		// nil is none of its own: a look the daemon gives again
		return "", r.SetKeys(agent, []yamlcompat.Pair{{Key: key, Val: value}})
	default:
		return fmt.Sprintf("%s is not an agent's own field", key), nil
	}
	_, err = r.Register(agent, o)
	return "", err
}

// PinOnTool is the account agent is pinned to once it runs a model of vendor, another tool than its own, and whether its row takes that pin:
// its pin when that is an account of vendor, else as a new agent of the tool is pinned, so a pin to the old tool's account goes. A helper's
// pin is its agent's and is never written for it: one to another tool's account is left out when read (dropOtherToolPin).
func (r *Roster) PinOnTool(agent, vendor string) (pin string, write bool, err error) {
	cfg, err := r.Read(agent)
	if err != nil {
		return "", false, err
	}
	pin, _ = cfg["account"].(string)
	if pin = strings.TrimSpace(pin); pin != "" && AccountVendor(r.Home, pin) == vendor {
		return pin, false, nil
	}
	temp, err := r.isTemp(agent)
	if err != nil || temp {
		return "", false, err
	}
	return PinFor(r.Home, vendor), true, nil
}

// effortProblem is why agent's model does not take effort, "" when it does or its efforts are not known.
func (r *Roster) effortProblem(agent, effort string) string {
	cfg, err := r.Read(agent)
	if err != nil {
		return ""
	}
	own, model, _ := Parts(cfg)
	if _, m, ok := ModelTool(ToolModels(r.Home), own, model); ok && len(m.Efforts) > 0 && !contains(m.Efforts, effort) {
		return fmt.Sprintf("%s takes effort %s", model, strings.Join(m.Efforts, ", "))
	}
	return ""
}

// fieldChoices are the values of the agent fields that take one of a list.
var fieldChoices = map[string][]string{"effort": ValidEffort, "mode": Modes, "browser": BrowserModes}

// FieldProblem is why value is no value of the agent field key, or "".
func FieldProblem(key string, value any) string {
	text, _ := value.(string)
	if key == "mode" && value == nil {
		return ""
	}
	_, isBool := value.(bool)
	n, isInt := wholeNumber(value)
	if choices, ok := fieldChoices[key]; ok || key == "session_mode" && text != "" {
		if key == "session_mode" {
			choices = SessionModes
		}
		if !contains(choices, text) {
			return key + " must be one of " + strings.Join(choices, ", ")
		}
		return ""
	}
	switch key {
	case "model":
		if m := strings.TrimSpace(text); m == "" || textsafe.HasUnsafe(m) || !yamlcompat.IsPlainText(m) {
			return fmt.Sprintf("model %s would not be read back as text", quote(m))
		}
	case "sandbox":
		if !isBool {
			return key + " is on or off"
		}
	case "sandbox_allow":
		return SandboxAllowProblem(text)
	case "context_k":
		if !isInt || n < 1 || n > math.MaxInt64/1000 {
			return "context must be a whole number of thousands of tokens, at least 1"
		}
	case "repo":
		repo := strings.TrimSpace(text)
		if st, err := os.Stat(expand(repo)); repo == "" || textsafe.HasUnsafe(repo) || err != nil || !st.IsDir() {
			return fmt.Sprintf("repo %s is not a folder", quote(repo))
		}
	case "look":
		if _, ok := ParseLook(text); value != nil && !ok {
			return LookRule()
		}
	}
	return ""
}

// SessionMode is how the agent says its sessions run, "" when it follows its workspace.
func SessionMode(cfg Config) string {
	if v := orDefault(cfg, "session_mode", ""); contains(SessionModes, v) {
		return v
	}
	return ""
}

// SessionModeOf is how the agent's sessions run: as it says, else as its workspace says, else in Chat; err when it cannot be read.
func (r *Roster) SessionModeOf(agent string, cfg Config) (string, error) {
	if v := SessionMode(cfg); v != "" {
		return v, nil
	}
	if r.err != nil {
		return "", r.err
	}
	at, err := find(r.DB, agent)
	if err != nil || at.ws == 0 {
		return "chat", err
	}
	return WorkspaceSessionMode(r.DB, at.ws)
}

// WorkspaceSessionMode is how the sessions of workspace ws (its id) run unless an agent says.
func WorkspaceSessionMode(q db.Q, ws int64) (string, error) {
	var v string
	err := q.QueryRow("SELECT session_mode FROM workspaces WHERE id = ?", ws).Scan(&v)
	if err == nil && !contains(SessionModes, v) {
		v = "chat"
	}
	return v, err
}
