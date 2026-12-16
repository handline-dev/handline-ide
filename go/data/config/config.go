// Package config is config.yaml as every reader asks it: the one parse of the file, and each setting it keeps with its key, the values it
// takes and its default. The settings registry lists these same settings, so a screen shows the value the daemon runs on.
package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// Load is home's config.yaml; a missing file is empty. ok is false, and cfg empty, for one that cannot be read as a mapping (a parse
// error, a write caught half done).
func Load(home string) (cfg map[string]any, ok bool) {
	b, err := os.ReadFile(paths.ConfigFile(home))
	if err != nil {
		return map[string]any{}, os.IsNotExist(err)
	}
	v, err := yamlcompat.Parse(string(b))
	if m, isMap := v.(map[string]any); err == nil && isMap {
		return m, true
	}
	return map[string]any{}, false
}

// Kinds of value.
const (
	Bool   = "bool"
	Choice = "choice"
	Text   = "text"
	List   = "list"
)

// Checks of a text or a list beyond its kind.
const (
	ModelName  = "model"
	EffortName = "effort"
	Folder     = "folder"
	HostNames  = "hosts"
)

// Key is one setting config.yaml keeps. Flag, Word and Words are a Key read as its kind.
type Key struct {
	Name    string
	Kind    string
	Choices []string
	// Default is the value in force without one of the setting's own; nil is none, and for a Folder the user's own (paths.Projects).
	Default any
	Check   string
}

// Own is what cfg (config.yaml, or an agent's row) says for k; ok is false when it says nothing, or no value of k.
func (k Key) Own(cfg map[string]any) (v any, ok bool) {
	switch k.Kind {
	case Bool:
		v, ok = cfg[k.Name].(bool)
		return v, ok
	case List:
		return texts(cfg[k.Name])
	}
	s, ok := cfg[k.Name].(string)
	switch {
	case !ok:
	case k.Kind == Choice:
		ok = slices.Contains(k.Choices, s)
	case k.Check == ModelName:
		ok = ValidModel(s)
	case k.Check == Folder:
		ok = filepath.IsAbs(s) && !textsafe.HasUnsafe(s)
		s = filepath.Clean(s)
	}
	return s, ok
}

// Value is k's value in force under cfg, config.yaml as Load reads it.
func (k Key) Value(cfg map[string]any) any {
	if v, ok := k.Own(cfg); ok {
		return v
	}
	if k.Check == Folder {
		return paths.Projects()
	}
	return k.Default
}

// For is k's value for an agent: its row's own, else the one in force under cfg.
func (k Key) For(row, cfg map[string]any) any {
	if v, ok := k.Own(row); ok {
		return v
	}
	return k.Value(cfg)
}

// texts is the texts v lists, anything else in it left out; ok is false only when v is nil. A v that is no list names none, so a
// mistyped network_addresses serves no host, not the ones served when it is unset.
func texts(v any) (any, bool) {
	if v == nil {
		return nil, false
	}
	l, _ := v.([]any)
	out := make([]string, 0, len(l))
	for _, x := range l {
		if s, ok := x.(string); ok && s != "" {
			out = append(out, s)
		}
	}
	return out, true
}

// Flag is a true or false setting.
type Flag struct{ Key }

// In is f's value in force under cfg.
func (f Flag) In(cfg map[string]any) bool { return f.Value(cfg) == true }

// Of is In of home's config.yaml, read now.
func (f Flag) Of(home string) bool { cfg, _ := Load(home); return f.In(cfg) }

// Word is a text or choice setting.
type Word struct{ Key }

// In is w's value in force under cfg.
func (w Word) In(cfg map[string]any) string { s, _ := w.Value(cfg).(string); return s }

// Of is In of home's config.yaml, read now.
func (w Word) Of(home string) string { cfg, _ := Load(home); return w.In(cfg) }

// Words is a list setting.
type Words struct{ Key }

// Of is the list home's config.yaml names, read now; nil when it names none, not nil for an empty list.
func (w Words) Of(home string) []string {
	cfg, _ := Load(home)
	l, _ := w.Value(cfg).([]string)
	return l
}

// ModelMax is how long a model name may be, in characters.
const ModelMax = 100

// ValidModel is whether s can be handed to a vendor's CLI as its model: one word, not an option.
func ValidModel(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && !textsafe.HasUnsafe(s) && !strings.ContainsAny(s, " '\"") &&
		utf8.RuneCountInString(s) <= ModelMax
}
