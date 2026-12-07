package settingsreg

import (
	"context"
	"database/sql"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/scheduler/leases"
	"github.com/handline/handline/go/scheduler/settings"
)

// ClusterValues is every cluster value by its config.yaml key, worked out here and nowhere else: config.yaml's where it is a value of
// the setting, else the setting's Default; the cluster's name as the board keeps it.
func ClusterValues(home string, q *sql.DB) map[string]any {
	cfg := usage.LoadConfig(home)
	out := map[string]any{}
	for _, d := range ConfigKeys() {
		if d.store == storeMeta {
			out[d.Key] = clusterName(q)
			continue
		}
		out[d.ClusterKey()] = d.valueIn(cfg)
	}
	if out["bg_notice_s"] == nil { // it follows idle close, at least a second
		park, _ := asInt(out["park_timeout_s"])
		out["bg_notice_s"] = max(park, 1)
	}
	return out
}

// ClusterInt is the cluster value of key, an Int setting kept in config.yaml, as ClusterValues has it.
func ClusterInt(home, key string) int64 {
	d, _ := Lookup(key)
	n, _ := asInt(d.valueIn(usage.LoadConfig(home)))
	return n
}

// valueIn is d's cluster value in cfg, config.yaml as read: its own where it is a value of d, else d's Default.
func (d Def) valueIn(cfg usage.Config) any {
	v, set := cfg[d.ClusterKey()]
	if (!set || !d.Valid(v)) && d.Check == "folder" {
		return paths.Projects() // the user's own folder: no built-in value the registry could list
	}
	if !set || !d.Valid(v) {
		return d.Default
	}
	if n, ok := asInt(v); ok && d.Kind == Int {
		return n
	}
	return v
}

func clusterName(q *sql.DB) string {
	var name sql.NullString
	if q == nil || q.QueryRowContext(context.Background(), "SELECT value FROM meta WHERE name = ?", settings.ClusterNameKey).Scan(&name) != nil {
		return "" // none named yet, or the board cannot say
	}
	return name.String
}

// Valid is whether v, as config.yaml holds it, is a value of d: its kind, within its bounds, one of its choices, and passing its check.
func (d Def) Valid(v any) bool {
	if !d.KindOK(v) {
		return false
	}
	switch d.Kind {
	case Int:
		n, _ := asInt(v)
		return n >= d.Min && (d.Max == 0 || n <= d.Max)
	case Number:
		f, _ := asFloat(v)
		return f >= float64(d.Min) && (d.Max == 0 || f <= float64(d.Max))
	case Choice:
		return slices.Contains(d.Choices, v.(string))
	}
	s, _ := v.(string)
	switch d.Check {
	case "model":
		return team.ValidModelName(s)
	case "folder":
		return filepath.IsAbs(s) && !textsafe.HasUnsafe(s)
	case "line":
		return strings.TrimSpace(s) != "" // blank is the built-in prompt
	case "lo-hi":
		_, _, ok := leases.ParsePortRange(s)
		return ok
	}
	return true
}
