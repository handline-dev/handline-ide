package codex

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"sync"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

var (
	_ agent.ModelLister  = Account{}
	_ agent.ModelFetcher = Account{}
)

// Title is the CLI's name as a person knows it.
func (Account) Title() string { return "Codex" }

// modelsCache is codex's own model list, models_cache.json in its home: a model whose visibility is hide is not in its picker.
type modelsCache struct {
	FetchedAt time.Time `json:"fetched_at"`
	Models    []struct {
		Slug        string `json:"slug"`
		DisplayName string `json:"display_name"`
		Visibility  string `json:"visibility"`
		Priority    int    `json:"priority"`
		Default     string `json:"default_reasoning_level"`
		Levels      []struct {
			Effort string `json:"effort"`
		} `json:"supported_reasoning_levels"`
	} `json:"models"`
}

// slugRe reads a slug as gpt-<version>-<family>: gpt-5.6-luna is family luna, version 5.6.
var slugRe = regexp.MustCompile(`^gpt-(\d+(?:\.\d+)*)(?:-(.+))?$`)

// Models is the models codex lists in its picker, in its own order; false when configDir holds no model list that reads.
func (Account) Models(configDir string) (agent.Catalog, bool) {
	b, err := os.ReadFile(filepath.Join(configDir, "models_cache.json"))
	var c modelsCache
	if err != nil || json.Unmarshal(b, &c) != nil {
		return agent.Catalog{}, false
	}
	sort.SliceStable(c.Models, func(i, j int) bool { return c.Models[i].Priority < c.Models[j].Priority })
	ms := []agent.Model{}
	for _, m := range c.Models {
		if m.Slug == "" || m.Visibility != "list" {
			continue
		}
		family, version := m.Slug, ""
		if s := slugRe.FindStringSubmatch(m.Slug); s != nil {
			family, version = "gpt", s[1]
			if s[2] != "" {
				family = s[2]
			}
		}
		levels := []string{}
		for _, l := range m.Levels {
			levels = append(levels, l.Effort)
		}
		ms = append(ms, agent.Model{ID: m.Slug, Name: m.DisplayName, Family: family, Version: version, Efforts: levels, DefaultEffort: m.Default})
	}
	if len(ms) == 0 {
		return agent.Catalog{}, false
	}
	agent.MarkShort(ms, func(agent.Model) bool { return true }) // codex's picker lists every listed model at its top level
	return agent.Catalog{Fetched: c.FetchedAt, Models: ms}, true
}

// HeldModels is every model of the account's catalog. codex refuses a turn on a model that is not in it.
// Every placement and heartbeat asks, and the file is hundreds of kilobytes: it is parsed again only once it changed.
func (Account) HeldModels(configDir string) ([]string, bool) {
	path := filepath.Join(configDir, "models_cache.json")
	fi, err := os.Stat(path)
	if err != nil {
		return nil, false
	}
	if was, ok := heldRead.Load(path); ok {
		if h := was.(heldList); h.size == fi.Size() && h.mod.Equal(fi.ModTime()) {
			return h.ids, len(h.ids) > 0
		}
	}
	b, err := os.ReadFile(path)
	var c modelsCache
	if err != nil || json.Unmarshal(b, &c) != nil {
		return nil, false // not kept: a half-written file is read again
	}
	var ids []string
	for _, m := range c.Models {
		if m.Slug != "" {
			ids = append(ids, m.Slug)
		}
	}
	heldRead.Store(path, heldList{fi.Size(), fi.ModTime(), ids})
	return ids, len(ids) > 0
}

// heldList is a model list as HeldModels last read it, by path in heldRead.
type heldList struct {
	size int64
	mod  time.Time
	ids  []string
}

var heldRead sync.Map

// FetchModels runs `codex debug models` under the account's CODEX_HOME: it fetches the account's own model catalog into
// models_cache.json with no model call and leaves auth.json as it was. Its printed list is not read; the file is.
func (a Account) FetchModels(configDir string) error {
	exe, err := exec.LookPath("codex")
	if err != nil {
		return err
	}
	if code, _ := agent.Run(30*time.Second, append(os.Environ(), a.ConfigDirEnv()+"="+configDir), exe, "debug", "models"); code != 0 {
		return fmt.Errorf("codex debug models exited %d", code)
	}
	return nil
}
