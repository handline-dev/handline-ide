package team

import (
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/yamlcompat"
)

// DefaultsVendors are the vendors whose new agents take a model and effort from config.yaml (DefaultModelKey, DefaultEffortKey).
var DefaultsVendors = []string{"claude", "codex"}

// DefaultModelKey and DefaultEffortKey are config.yaml's names for the model and effort a new agent of vendor gets when it is registered
// with none: default_model_claude, default_effort_codex and so on.
func DefaultModelKey(vendor string) string  { return "default_model_" + vendor }
func DefaultEffortKey(vendor string) string { return "default_effort_" + vendor }

// ModelMax is how long a model name may be, in characters.
const ModelMax = 100

// ValidModelName is whether s can be handed to a vendor's CLI as its model: one word, not an option.
func ValidModelName(s string) bool {
	return s != "" && !strings.HasPrefix(s, "-") && !textsafe.HasUnsafe(s) && !strings.ContainsAny(s, " '\"") &&
		utf8.RuneCountInString(s) <= ModelMax
}

// builtinModel is vendor's model when nothing sets one: sonnet for claude; "" for any other, which its CLI reads as its own default.
func builtinModel(vendor string) string {
	if vendor == DefaultVendor {
		return DefaultModel
	}
	return ""
}

// NewAgentDefaultsOf is the model and effort a new agent of vendor gets under cfg, config.yaml as read: its default_model_<vendor> and
// default_effort_<vendor>, else the built-in ones.
func NewAgentDefaultsOf(cfg map[string]any, vendor string) (model, effort string) {
	model, effort = builtinModel(vendor), DefaultEffort
	if m, ok := cfg[DefaultModelKey(vendor)].(string); ok && ValidModelName(m) {
		model = m
	}
	if e, ok := cfg[DefaultEffortKey(vendor)].(string); ok && contains(ValidEffort, e) {
		effort = e
	}
	return model, effort
}

// NewAgentDefaults is NewAgentDefaultsOf home's config.yaml; one that cannot be read sets nothing.
func NewAgentDefaults(home, vendor string) (model, effort string) {
	return NewAgentDefaultsOf(config(home), vendor)
}

// config is home's config.yaml, nil when it cannot be read.
func config(home string) map[string]any {
	b, err := os.ReadFile(paths.ConfigFile(home))
	if err != nil {
		return nil
	}
	v, err := yamlcompat.Parse(string(b))
	if err != nil {
		return nil
	}
	m, _ := v.(map[string]any)
	return m
}

// ProjectsKey is config.yaml's name for the folder a new workspace's or a clone's folder is made in when none is given.
const ProjectsKey = "projects_folder"

// ProjectsOf is that folder under cfg: projects_folder when it is an absolute path on one line, else paths.Projects.
func ProjectsOf(cfg map[string]any) string {
	if s, ok := cfg[ProjectsKey].(string); ok && filepath.IsAbs(s) && !textsafe.HasUnsafe(s) {
		return filepath.Clean(s)
	}
	return paths.Projects()
}

// Projects is ProjectsOf home's config.yaml.
func Projects(home string) string { return ProjectsOf(config(home)) }
