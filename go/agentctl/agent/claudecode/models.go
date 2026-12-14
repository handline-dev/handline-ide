package claudecode

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

var _ agent.ModelLister = Driver{}

// Title is the CLI's name as a person knows it.
func (Driver) Title() string { return "Claude Code" }

// catalogFile is claude's own model list as its /model picker reads it: cache/model-catalog/<id>-cc.json under the config dir. Each
// model's section is main for the picker's top level and overflow for what it folds behind More models.
type catalogFile struct {
	FetchedAt int64 `json:"fetchedAt"`
	Catalog   struct {
		Config struct {
			Models []struct {
				ID        string `json:"id"`
				Name      string `json:"name"`
				ShortName string `json:"short_name"`
				Section   string `json:"section"`
				Runtime   struct {
					Family        string   `json:"family"`
					EffortLevels  []string `json:"effort_levels"`
					DefaultEffort string   `json:"default_effort"`
				} `json:"runtime"`
			} `json:"models"`
		} `json:"config"`
	} `json:"catalog"`
}

// versionRe takes the version from a model id: claude-opus-5-5 and claude-haiku-4-5-20251001 give 5-5 and 4-5.
var versionRe = regexp.MustCompile(`^claude-[a-z]+-(\d+(?:-\d{1,2})?)(?:-|\[|$)`)

// ModelVersion is the version a claude model id names, as "5.5"; "" for an id that names none.
func ModelVersion(id string) string {
	m := versionRe.FindStringSubmatch(id)
	if m == nil {
		return ""
	}
	return strings.ReplaceAll(m[1], "-", ".")
}

// Models is the model list the newest catalog file in configDir holds; false when it holds none that reads.
func (Driver) Models(configDir string) (agent.Catalog, bool) {
	files, _ := filepath.Glob(filepath.Join(configDir, "cache", "model-catalog", "*-cc.json"))
	var best catalogFile
	found := false
	for _, f := range files {
		b, err := os.ReadFile(f)
		var c catalogFile
		if err != nil || json.Unmarshal(b, &c) != nil || len(c.Catalog.Config.Models) == 0 {
			continue
		}
		if !found || c.FetchedAt > best.FetchedAt {
			best, found = c, true
		}
	}
	if !found {
		return agent.Catalog{}, false
	}
	var ms []agent.Model
	top := map[string]bool{}
	for _, m := range best.Catalog.Config.Models {
		family := m.Runtime.Family
		if family == "" {
			family = strings.ToLower(m.ShortName)
		}
		if m.ID == "" || family == "" {
			continue
		}
		top[m.ID] = m.Section == "main"
		ms = append(ms, agent.Model{ID: m.ID, Name: m.Name, Family: family, Version: ModelVersion(m.ID), Efforts: nonNil(m.Runtime.EffortLevels),
			DefaultEffort: m.Runtime.DefaultEffort})
	}
	agent.MarkShort(ms, func(m agent.Model) bool { return top[m.ID] })
	return agent.Catalog{Fetched: time.UnixMilli(best.FetchedAt), Models: ms}, true
}

func nonNil(xs []string) []string {
	if xs == nil {
		return []string{}
	}
	return xs
}
