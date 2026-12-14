package codex

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

var _ agent.ModelLister = Account{}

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
