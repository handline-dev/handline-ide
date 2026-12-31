package agent

import (
	"strconv"
	"strings"
	"time"
)

// Model is one model a CLI offers, as the CLI's own model list says it: the id it takes as its model, the name its picker shows, its
// family and version, the effort levels it takes (none: it takes no effort) and its own default among them. Short is whether it is on
// the short list: the newest version of its family among the models the CLI's picker shows at its top level; the rest go under More models.
type Model struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Family        string   `json:"family"`
	Version       string   `json:"version"`
	Efforts       []string `json:"efforts"`
	DefaultEffort string   `json:"default_effort"`
	Short         bool     `json:"short"`
}

// Catalog is a CLI's model list as one config dir keeps it, and when the CLI fetched it.
type Catalog struct {
	Fetched time.Time
	Models  []Model
}

// ModelLister is an Account whose CLI keeps its model list in its config dir; Title is the CLI's name as a person knows it.
type ModelLister interface {
	Title() string
	Models(configDir string) (Catalog, bool)
}

// ModelFetcher is an Account whose CLI writes its model list into a config dir only when it runs, and can be asked to fetch it with no
// model call: a login alone leaves the account with no list until then.
type ModelFetcher interface {
	FetchModels(configDir string) error
}

// ModelHolder is an Account whose CLI keeps a list of every model its login can run, those its picker hides too: ok is false when
// configDir holds no such list that reads.
type ModelHolder interface {
	HeldModels(configDir string) (ids []string, ok bool)
}

// MarkShort sets Short on the newest version of each family among the models top says the picker shows at its top level.
func MarkShort(ms []Model, top func(Model) bool) {
	best := map[string]int{}
	for i, m := range ms {
		if !top(m) {
			continue
		}
		if j, ok := best[m.Family]; !ok || NewerVersion(m.Version, ms[j].Version) {
			best[m.Family] = i
		}
	}
	for _, i := range best {
		ms[i].Short = true
	}
}

// NewerVersion is whether dotted version a ("5.5") is newer than b ("5"); a part that is not a number counts as 0.
func NewerVersion(a, b string) bool {
	pa, pb := strings.Split(a, "."), strings.Split(b, ".")
	for i := range max(len(pa), len(pb)) {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x > y
		}
	}
	return false
}
