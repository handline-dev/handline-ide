package team

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/kit/paths"
)

// An agent's tool (its vendor's CLI) goes with its model: each tool's models are the ones its own CLI lists, and a model names its tool.

// ClaudeFamilies are the claude model families the claude CLI takes as they are, and usage prices by name: the models offered for claude
// when no claude account holds the CLI's own model list yet.
var ClaudeFamilies = []string{"fable", "mythos", "opus", "sonnet", "haiku"}

// ToolMovedKind is the event a start on a new tool leaves, a line in the agent's chat: from and to are the vendors, by who changed its
// model ("" for no one named).
const ToolMovedKind = "tool_moved"

// ToolTitle is vendor's CLI as a person knows it ("Claude Code", "Codex"); the vendor's own name for one that gives none.
func ToolTitle(vendor string) string {
	if l, ok := facts(vendor).(agent.ModelLister); ok && facts(vendor).Name() == vendor {
		return l.Title()
	}
	return vendor
}

// ToolModels is each tool's models by vendor: the newest model list any account of that vendor holds, in the CLI's own order. Claude
// with no list held is its families, each short and taking every effort; another tool with none has no models.
func ToolModels(home string) map[string][]agent.Model {
	out := map[string][]agent.Model{}
	best := map[string]agent.Catalog{}
	for _, acct := range paths.ListAccounts(home) {
		v := AccountVendor(home, acct)
		l, ok := facts(v).(agent.ModelLister)
		if !ok || CheckVendor(v) != nil {
			continue
		}
		dir, err := AccountConfigDir(home, acct)
		if err != nil {
			continue
		}
		if c, ok := l.Models(dir); ok && (best[v].Models == nil || c.Fetched.After(best[v].Fetched)) {
			best[v] = c
		}
	}
	for v, c := range best {
		out[v] = c.Models
	}
	if _, ok := out[DefaultVendor]; !ok {
		for _, f := range ClaudeFamilies {
			out[DefaultVendor] = append(out[DefaultVendor], agent.Model{ID: f, Name: strings.ToUpper(f[:1]) + f[1:], Family: f,
				Efforts: slices.Clone(ValidEffort), DefaultEffort: DefaultEffort, Short: true})
		}
	}
	return out
}

// ModelTool is the tool model is of, for an agent of tool own, and the model as its list has it, under models (ToolModels): an id a
// list names, a claude family (opus: its short model), a claude id no list names yet (no efforts known), or any model of own when no
// list of own's is held (its CLI's own word, as before lists were read). ok is false for a model of no known tool. A context suffix
// ("opus[1m]") is read past.
func ModelTool(models map[string][]agent.Model, own, model string) (vendor string, m agent.Model, ok bool) {
	id, _, _ := strings.Cut(strings.TrimSpace(model), "[")
	for _, v := range slices.Sorted(maps.Keys(models)) {
		for _, x := range models[v] {
			if x.ID == id {
				return v, x, true
			}
		}
	}
	for _, x := range models[DefaultVendor] {
		if x.Family == id && x.Short {
			return DefaultVendor, x, true
		}
	}
	if slices.Contains(ClaudeFamilies, id) {
		return DefaultVendor, agent.Model{ID: id, Family: id}, true
	}
	if strings.HasPrefix(id, "claude-") {
		return DefaultVendor, agent.Model{ID: id}, true
	}
	if own != DefaultVendor && len(models[own]) == 0 {
		return own, agent.Model{ID: id}, true
	}
	return "", agent.Model{}, false
}

// NoToolOf is the refusal of a model of no known tool.
func NoToolOf(model string) string {
	var titles []string
	for _, v := range KnownVendors() {
		if _, ok := facts(v).(agent.ModelLister); ok {
			titles = append(titles, ToolTitle(v))
		}
	}
	return fmt.Sprintf("model %s is not one %s offers", quote(model), strings.Join(titles, " or "))
}

// EffortFor is the effort an agent takes to model m of vendor: effort when m takes it or its efforts are not known, else the tool's
// default effort for a new agent (config.yaml's default_effort_<vendor>) when m takes that, else m's own default when Handline has it.
func EffortFor(home, vendor string, m agent.Model, effort string) string {
	if len(m.Efforts) == 0 || slices.Contains(m.Efforts, effort) {
		return effort
	}
	if _, def := NewAgentDefaults(home, vendor); slices.Contains(m.Efforts, def) {
		return def
	}
	if slices.Contains(ValidEffort, m.DefaultEffort) {
		return m.DefaultEffort
	}
	return effort
}

// FetchModelList has the CLI of account fetch its model list when it is a CLI that can (agent.ModelFetcher) and the account holds none
// yet: a login leaves a codex account with none until codex has run, and ToolModels offers that tool nothing. Nothing to fetch is nil.
func FetchModelList(home, acct string) error {
	v := AccountVendor(home, acct)
	if CheckVendor(v) != nil {
		return nil
	}
	f, ok := facts(v).(agent.ModelFetcher)
	l, lists := facts(v).(agent.ModelLister)
	if !ok || !lists {
		return nil
	}
	dir, err := AccountConfigDir(home, acct)
	if err != nil {
		return err
	}
	if _, held := l.Models(dir); held {
		return nil
	}
	return f.FetchModels(dir)
}

// FetchModelLists fetches the model list of each logged-in account that holds none (FetchModelList), telling log one line for each
// that fails; it stops between accounts once stop is closed.
func FetchModelLists(home string, stop <-chan struct{}, log func(format string, args ...any)) {
	accts := Accounts{Home: home}
	for _, acct := range paths.ListAccounts(home) {
		select {
		case <-stop:
			return
		default:
		}
		if _, ok := facts(AccountVendor(home, acct)).(agent.ModelFetcher); !ok {
			continue
		}
		if in, known := accts.LoginState(acct); !in || !known {
			continue
		}
		if err := FetchModelList(home, acct); err != nil {
			log("  models: %s: %v", acct, err)
		}
	}
}
