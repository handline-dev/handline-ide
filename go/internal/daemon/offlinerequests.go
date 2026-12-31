package daemon

import (
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/reads"
)

// offlineKnown says when an old offline notice can be compared after this master starts.
func (d *Daemon) offlineKnown(node string) bool {
	if d.nodes == nil {
		return false
	}
	known, err := team.NodeKnown(d.db, node)
	if err != nil {
		return false
	}
	if !known {
		return true
	}
	state := d.nodes.State(node)
	return state.Why != nodes.DownNotHeard || state.Away(d.nodes.Now())
}

// offlineDevices reads the movable work for each established offline spell.
func (d *Daemon) offlineDevices(q *sql.DB, person string) ([]map[string]any, error) {
	if d.nodes == nil || d.cfg.Session == nil {
		return nil, nil
	}
	session := d.cfg.Session()
	if session == nil || session.TaskPlaces == nil {
		return nil, nil
	}
	nodes, err := reads.OfflineNodes(q)
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for _, node := range nodes {
		if !d.nodes.OfflineHour(node.Node, node.Seen) {
			continue
		}
		ids, err := reads.OfflineTasks(q, node.Node)
		if err != nil {
			return nil, err
		}
		var movable []map[string]any
		for _, id := range ids {
			places, err := session.TaskPlaces(id, person)
			if err != nil {
				return nil, err
			}
			if !places.CanMove {
				continue
			}
			for _, place := range places.Places {
				if place.Node != node.Node && place.UnavailableReason == nil {
					movable = append(movable, map[string]any{"task": id, "from": node.Node})
					break
				}
			}
		}
		if len(movable) == 0 {
			continue
		}
		since := time.Unix(node.Seen, 0).UTC().Format(time.RFC3339)
		title := node.Name + " is offline"
		out = append(out, map[string]any{"kind": "offline_device", "id": fmt.Sprintf("%s@%d", node.Node, node.Seen), "task": nil, "agent": nil, "title": title, "need": "decision", "since": time.Unix(node.Seen+3600, 0).UTC().Format(time.RFC3339), "offline_device": map[string]any{"node": node.Node, "since": since, "tasks": movable}})
	}
	return out, nil
}

func (d *Daemon) offlineSignature() string {
	if d.nodes == nil {
		return ""
	}
	nodes, err := reads.OfflineNodes(d.db)
	if err != nil {
		return ""
	}
	var eligible []string
	for _, node := range nodes {
		if d.nodes.State(node.Node).Away(d.nodes.Now()) {
			eligible = append(eligible, "away:"+node.Node)
		}
		if d.nodes.OfflineHour(node.Node, node.Seen) {
			eligible = append(eligible, fmt.Sprintf("%s@%d", node.Node, node.Seen))
		}
	}
	return strings.Join(eligible, ",")
}
