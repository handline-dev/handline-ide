package team

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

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

// ModelListEvery is how often a machine fetches its accounts' model lists again, so a list follows an updated CLI or a changed plan.
const ModelListEvery = time.Hour

// LoggedInNames is each account of home's board that holds a login, asking no further account's CLI once stop is closed. A runner has no
// board: it names its account folders itself.
func LoggedInNames(home string, stop <-chan struct{}) []string {
	accts := Accounts{Home: home}
	var in []string
	for _, acct := range paths.ListAccounts(home) {
		select {
		case <-stop:
			return in
		default:
		}
		if accts.LoggedIn(acct) {
			in = append(in, acct)
		}
	}
	return in
}

// FetchModelLists fetches the model list of each of the logged-in accounts whose CLI can (agent.ModelFetcher), telling log one line
// for each that fails. Once stop is closed it returns without waiting for a CLI still running, so a close waits for it: it reads home's
// board, and a read after the close would open the board again.
func FetchModelLists(home string, accounts []string, stop <-chan struct{}, log func(format string, args ...any)) {
	for _, acct := range accounts {
		select {
		case <-stop:
			return
		default:
		}
		f, ok := facts(AccountVendor(home, acct)).(agent.ModelFetcher)
		if !ok {
			continue
		}
		dir, err := AccountConfigDir(home, acct)
		if err == nil {
			ran := make(chan error, 1)
			go func() { ran <- f.FetchModels(dir) }()
			select {
			case <-stop:
				return
			case err = <-ran:
			}
		}
		if err != nil {
			log("  models: %s: %v", acct, err)
		}
	}
}

// KeepModelLists is FetchModelLists of accounts' answer now and every ModelListEvery, until stop is closed.
func KeepModelLists(home string, accounts func() []string, stop <-chan struct{}, log func(format string, args ...any)) {
	t := time.NewTicker(ModelListEvery)
	defer t.Stop()
	for {
		FetchModelLists(home, accounts(), stop, log)
		select {
		case <-stop:
			return
		case <-t.C:
		}
	}
}

// ListsModels is whether vendor's CLI keeps a list of every model a login can run (agent.ModelHolder).
func ListsModels(vendor string) bool {
	_, ok := facts(vendor).(agent.ModelHolder)
	return ok
}

// HeldModels is every model account acct of home can run, as its CLI's list has it; nil when its CLI keeps no such list or it was
// not read.
func HeldModels(home, acct string) []string {
	h, ok := facts(AccountVendor(home, acct)).(agent.ModelHolder)
	if !ok {
		return nil
	}
	dir, err := AccountConfigDir(home, acct)
	if err != nil {
		return nil
	}
	ids, _ := h.HeldModels(dir)
	return ids
}
