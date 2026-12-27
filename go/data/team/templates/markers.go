package templates

import (
	"fmt"
	"io/fs"
	"path"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Marker says that a folder holding File (a glob over the names in it; a trailing slash is a folder) makes the Make tags. With Has the
// file's text must hold one of them, and none of Not; With names a second entry that must sit beside it.
type Marker struct {
	File string   `yaml:"file"`
	Has  []string `yaml:"has"`
	Not  []string `yaml:"not"`
	With string   `yaml:"with"`
	Make []string `yaml:"make"`
}

// Folder is one folder's top level as the marker rules see it: Entries are its names (a folder's ends in a slash) and Read is a file's
// text, cut to a size that holds what a marker looks for, "" when it cannot be read.
type Folder interface {
	Entries() []string
	Read(name string) string
}

// LoadMarkers reads markers.yaml of f, each tag of it one of the what-you-make tags.
func LoadMarkers(f fs.FS, tags Tags) ([]Marker, error) {
	b, err := fs.ReadFile(f, "markers.yaml")
	if err != nil {
		return nil, err
	}
	var list []Marker
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("markers.yaml: %w", err)
	}
	for _, m := range list {
		if _, err := path.Match(m.File, ""); err != nil || m.File == "" || len(m.Make) == 0 {
			return nil, fmt.Errorf("markers.yaml: %q needs a glob and make tags", m.File)
		}
		for _, t := range m.Make {
			if _, ok := tags.Make[t]; !ok {
				return nil, fmt.Errorf("markers.yaml: tag %q is not a what-you-make tag in tags.yaml", t)
			}
		}
	}
	return list, nil
}

// MakeTags are the what-you-make tags the markers find in folder, each once, sorted.
func MakeTags(markers []Marker, folder Folder) []string {
	entries := folder.Entries()
	has := func(glob string) (names []string) {
		for _, e := range entries {
			if ok, _ := path.Match(glob, e); ok && strings.HasSuffix(e, "/") == strings.HasSuffix(glob, "/") {
				names = append(names, e)
			}
		}
		return names
	}
	var out []string
	for _, m := range markers {
		if m.With != "" && len(has(m.With)) == 0 {
			continue
		}
		for _, name := range has(m.File) {
			if m.matches(name, folder) {
				out = append(out, m.Make...)
				break
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func (m Marker) matches(name string, folder Folder) bool {
	if len(m.Has) == 0 && len(m.Not) == 0 {
		return true
	}
	if strings.HasSuffix(name, "/") {
		return false
	}
	text := folder.Read(name)
	anyOf := func(words []string) bool {
		return slices.ContainsFunc(words, func(w string) bool { return strings.Contains(text, w) })
	}
	return (len(m.Has) == 0 || anyOf(m.Has)) && !anyOf(m.Not)
}

// Suggestion is the team a person's folders point to: Facts are the make tags found, each with the number of folders it was found in.
type Suggestion struct {
	Team Team
	// Matched is whether any found tag is one the team makes; false when it is only the fallback.
	Matched bool
}

// Suggest is the team that makes most of the found tags (the keys of found). Ties go to the team with fewest tags the folders do not
// show, then, when review is true, to one with a reviewer or a merger (a review work tag or a land_by rule), then to the fewest agents,
// then the key. With nothing in common the team of fewest agents is the answer.
func (c *Catalogue) Suggest(found map[string]int, review bool) (Suggestion, bool) {
	type score struct {
		t               Team
		overlap, absent int
		reviewer        bool
	}
	var best *score
	for _, t := range c.Teams {
		if t.NotSuggested {
			continue
		}
		s := score{t: t}
		for _, tag := range t.Tags {
			if found[tag] > 0 {
				s.overlap++
			} else {
				s.absent++
			}
		}
		_, landBy := t.Rules["land_by"]
		s.reviewer = review && (landBy || slices.Contains(t.WorkTags, "review"))
		if best == nil || better(s.overlap, s.absent, s.reviewer, len(s.t.Agents), s.t.Key, best.overlap, best.absent, best.reviewer, len(best.t.Agents), best.t.Key) {
			cp := s
			best = &cp
		}
	}
	if best == nil {
		return Suggestion{}, false
	}
	return Suggestion{Team: best.t, Matched: best.overlap > 0}, true
}

func better(overlap, absent int, reviewer bool, agents int, key string, bo, ba int, br bool, bn int, bk string) bool {
	if overlap == 0 && bo == 0 { // nothing in common: the smallest team
		return agents < bn || (agents == bn && key < bk)
	}
	switch {
	case overlap != bo:
		return overlap > bo
	case absent != ba:
		return absent < ba
	case reviewer != br:
		return reviewer
	case agents != bn:
		return agents < bn
	}
	return key < bk
}
