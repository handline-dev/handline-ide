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

// LandedDeadlineKey is how long, in seconds, a gate that waits for a pull request to land watches when no time box is given. A pull
// request can wait days for a review, and a gate that timed out every day would bring its task back to its holder each time, to no
// use; so its own default is a week, where any other gate's is a day.
const (
	LandedDeadlineKey = "landed_deadline_s"
	LandedDeadlineS   = 7 * 24 * 3600
)

// LandedDeadline is home's landed_deadline_s: a whole number of seconds above zero, else LandedDeadlineS.
func LandedDeadline(home string) int64 {
	switch n := config(home)[LandedDeadlineKey].(type) {
	case int64:
		if n > 0 {
			return n
		}
	case int:
		if n > 0 {
			return int64(n)
		}
	}
	return LandedDeadlineS
}

// ScreenFixLinesKey is how many lines a change may change and still be a fix to a screen: one that only edits existing non-test files
// of the screen work goes to its land_by agent with an automatic OK when its finish carries a fresh-eyes record; any other screen change
// waits for the founder. Global and per agent; 0 sends every screen change to the founder.
const (
	ScreenFixLinesKey = "screen_fix_lines"
	ScreenFixLines    = 150
)

// ScreenFixLinesOf is the agent's own screen_fix_lines (agentCfg, as Roster.Read gives it), then home's, then ScreenFixLines.
func ScreenFixLinesOf(home string, agentCfg map[string]any) int64 {
	for _, m := range []map[string]any{agentCfg, config(home)} {
		switch n := m[ScreenFixLinesKey].(type) {
		case int64:
			if n >= 0 {
				return n
			}
		case int:
			if n >= 0 {
				return int64(n)
			}
		}
	}
	return ScreenFixLines
}

// ScreenFixKnownFoldersKey is whether a screen fix takes its automatic OK only when every folder its change touches is one the agent's own
// work, approved by a person, touched before: a change in a new folder is Ready for the founder, with the folder named. Global and per
// agent; on by default.
const ScreenFixKnownFoldersKey = "screen_fix_known_folders"

// ScreenFixKnownFoldersOf is the agent's own screen_fix_known_folders (agentCfg, as Roster.Read gives it), then home's, then on.
func ScreenFixKnownFoldersOf(home string, agentCfg map[string]any) bool {
	for _, m := range []map[string]any{agentCfg, config(home)} {
		if on, ok := m[ScreenFixKnownFoldersKey].(bool); ok {
			return on
		}
	}
	return true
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
