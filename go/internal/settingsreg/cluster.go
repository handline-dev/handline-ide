package settingsreg

import (
	"database/sql"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
)

// ClusterValues is every cluster value by its config.yaml key, as the daemon itself reads it (config.Key.Value); the
// cluster's name as the board keeps it.
func ClusterValues(home string, q *sql.DB) map[string]any {
	cfg, _ := config.Load(home)
	out := map[string]any{}
	for _, d := range ConfigKeys() {
		if d.store == storeMeta {
			out[d.Key] = ClusterName(q)
			continue
		}
		out[d.ClusterKey()] = d.conf.Value(cfg)
	}
	return out
}

// ClusterName is the cluster's name (cluster_name, the board's); "" with no board or before the daemon's start gave it one.
func ClusterName(q *sql.DB) string {
	if q == nil {
		return ""
	}
	name, _, _ := db.Meta(q, db.ClusterNameKey) // "" when none is named yet, or the board cannot say
	return name
}
