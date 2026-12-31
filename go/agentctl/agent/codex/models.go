package codex

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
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
	By        string    `json:"client_version"` // the codex that wrote the list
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
// Another version's list is offered only until the installed one's is read: an empty menu would refuse every codex model.
func (Account) Models(configDir string) (agent.Catalog, bool) {
	list, _, ok := installedList(configDir)
	if !ok || len(list.catalog.Models) == 0 {
		return agent.Catalog{}, false
	}
	c := list.catalog
	c.Models = slices.Clone(c.Models)
	return c, true
}

// HeldModels is every model of the account's catalog, as the installed codex has it (installedList). codex refuses a turn on a model
// that is not in it.
// Every placement and heartbeat asks, and the file is hundreds of kilobytes: it is parsed again only once it changed.
func (Account) HeldModels(configDir string) ([]string, bool) {
	list, own, ok := installedList(configDir)
	if !ok || !own {
		return nil, false
	}
	return list.ids, len(list.ids) > 0
}

// installedList is the model list of configDir for the codex Handline starts here. A session opened before an update keeps the old
// binary and keeps writing the same file, so the file counts only when the installed version wrote it, or when either version is
// unknown; otherwise the last list that version wrote. With none read yet it is the file's and own is false.
func installedList(configDir string) (list modelList, own, ok bool) {
	path := filepath.Join(configDir, "models_cache.json")
	list, ok = readList(path)
	installed := BinaryVersion(Driver{}.Binary())
	if !ok || list.by == "" || installed == "" {
		return list, true, ok
	}
	key := [2]string{path, installed}
	if list.by == installed {
		ownLists.Store(key, list)
		return list, true, true
	}
	if was, found := ownLists.Load(key); found {
		return was.(modelList), true, true
	}
	return list, false, true
}

// modelList is a models_cache.json as readList last read it.
type modelList struct {
	size    int64
	mod     time.Time
	by      string // the codex that wrote it, empty when it does not say
	ids     []string
	catalog agent.Catalog // the picker's part of it
}

// readLists keeps each file as last read, by path; ownLists the last one the installed version wrote, by path and version.
var readLists, ownLists sync.Map

// readList is the file at path as it is now.
func readList(path string) (modelList, bool) {
	fi, err := os.Stat(path)
	if err != nil {
		return modelList{}, false
	}
	if was, ok := readLists.Load(path); ok {
		if l := was.(modelList); l.size == fi.Size() && l.mod.Equal(fi.ModTime()) {
			return l, true
		}
	}
	b, err := os.ReadFile(path)
	var c modelsCache
	if err != nil || json.Unmarshal(b, &c) != nil {
		return modelList{}, false // not kept: a half-written file is read again
	}
	l := modelList{size: fi.Size(), mod: fi.ModTime(), catalog: agent.Catalog{Fetched: c.FetchedAt, Models: c.listed()}}
	if v, ok := parseVersion(c.By); ok {
		l.by = fmt.Sprintf("%d.%d.%d", v[0], v[1], v[2])
	}
	for _, m := range c.Models {
		if m.Slug != "" {
			l.ids = append(l.ids, m.Slug)
		}
	}
	readLists.Store(path, l)
	return l, true
}

// listed is the models of c in codex's picker, in its order.
func (c modelsCache) listed() []agent.Model {
	sorted := slices.Clone(c.Models)
	sort.SliceStable(sorted, func(i, j int) bool { return sorted[i].Priority < sorted[j].Priority })
	ms := []agent.Model{}
	for _, m := range sorted {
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
	agent.MarkShort(ms, func(agent.Model) bool { return true }) // codex's picker lists every listed model at its top level
	return ms
}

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
