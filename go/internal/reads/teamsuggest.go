package reads

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/templates"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	suggestDirs      = 300      // folders looked in at most for one workspace
	suggestFileReads = 400      // files opened at most in one scan
	suggestFileBytes = 64 << 10 // of a file a marker looks in
)

// teamSuggest is team.suggest: the shipped team that makes what the workspace's folders make, by the markers in them. A rule over
// files and session counts alone, worked out on each call and stored nowhere.
func (e *Env) teamSuggest(_ *rpc.Conn, params map[string]any) (any, error) {
	who, _ := params["workspace"].(string)
	ws, err := e.workspaceID(who)
	if err != nil {
		return nil, err
	}
	folders, err := team.Folders(e.DB, ws)
	if err != nil {
		return nil, err
	}
	user := paths.UserHome()
	sessions := sessionsByRoot(user, time.Now())
	return suggestTeam(teamcatalogue.Shipped(), teamcatalogue.Markers(), folders, func(f string) int { return len(sessions[realpath(f)]) }, reviewKind(user, folders)), nil
}

// suggestTeam is team.suggest's answer for folders, sessions telling how many sessions of the last 30 days a folder had and review
// what the person uses that says review ("" for none). Only folders with a session count, all of them when none has.
func suggestTeam(c *templates.Catalogue, markers []templates.Marker, folders []string, sessions func(folder string) int, review string) map[string]any {
	active := slices.DeleteFunc(slices.Clone(folders), func(f string) bool { return sessions(f) == 0 })
	if len(active) == 0 {
		active = folders
	}
	reads, dirBudget := suggestFileReads, suggestDirs
	found := map[string]int{}
	for _, f := range active {
		for _, tag := range folderTags(markers, f, &reads, &dirBudget) {
			found[tag]++
		}
	}
	facts := []any{}
	var labels []string
	for _, tag := range slices.SortedFunc(mapKeys(found), func(a, b string) int {
		if found[a] != found[b] {
			return found[b] - found[a]
		}
		return strings.Compare(a, b)
	}) {
		facts = append(facts, map[string]any{"tag": tag, "folders": found[tag]})
		labels = append(labels, c.Tags.Make[tag])
	}
	pick, _ := c.Suggest(found, review != "")
	why := "Nothing in your folders points to a kind of app yet"
	if len(labels) > 0 {
		if len(active) > 1 {
			labels = append(labels, fmt.Sprintf("%d repos", len(active)))
		}
		why = strings.Join(labels, " · ")
	}
	if review != "" {
		if len(labels) == 0 {
			why = ""
		} else {
			why += " · "
		}
		why += "you use a review " + review
	}
	return map[string]any{"template": pick.Team.Key, "why": why, "facts": facts}
}

func mapKeys(m map[string]int) func(yield func(string) bool) {
	return func(yield func(string) bool) {
		for k := range m {
			if !yield(k) {
				return
			}
		}
	}
}

// folderTags are the make tags of a folder and of its folders two levels down (apps/*), dot folders and node_modules left out; reads
// is what is left of the files the scan may open. At most suggestDirs folders are looked in.
func folderTags(markers []templates.Marker, root string, reads, dirBudget *int) []string {
	dirs := []string{root}
	for level, from := 0, 0; level < 2; level++ {
		to := len(dirs)
		for _, d := range dirs[from:to] {
			entries, _ := os.ReadDir(d)
			for _, e := range entries {
				if n := e.Name(); e.IsDir() && !strings.HasPrefix(n, ".") && n != "node_modules" && *dirBudget > 0 {
					*dirBudget--
					dirs = append(dirs, filepath.Join(d, n))
				}
			}
		}
		from = to
	}
	var out []string
	for _, d := range dirs {
		out = append(out, templates.MakeTags(markers, &scanDir{dir: d, reads: reads})...)
	}
	slices.Sort(out)
	return slices.Compact(out)
}

type scanDir struct {
	dir   string
	reads *int
}

func (d *scanDir) Entries() []string {
	list, _ := os.ReadDir(d.dir)
	var out []string
	for _, e := range list {
		n := e.Name()
		if e.IsDir() {
			n += "/"
		}
		out = append(out, n)
	}
	return out
}

func (d *scanDir) Read(name string) string {
	if *d.reads <= 0 {
		return ""
	}
	*d.reads--
	path := filepath.Join(d.dir, name)
	if fi, err := os.Lstat(path); err != nil || !fi.Mode().IsRegular() { // a pipe would block the open
		return ""
	}
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	b, _ := io.ReadAll(io.LimitReader(f, suggestFileBytes))
	return string(b)
}
