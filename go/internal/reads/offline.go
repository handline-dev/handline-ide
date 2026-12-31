package reads

import (
	"context"
	"database/sql"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// OfflineNode is a device's last recorded heartbeat and its display name.
type OfflineNode struct {
	Node, Name string
	Seen       int64
}

// OfflineNodes returns nodes with a recorded heartbeat.
func OfflineNodes(q *sql.DB) ([]OfflineNode, error) {
	rows, err := q.QueryContext(context.Background(), "SELECT n.id, n.last_seen, COALESCE(d.name, n.id) FROM nodes n LEFT JOIN devices d ON d.id = n.device WHERE n.last_seen IS NOT NULL ORDER BY n.id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var nodes []OfflineNode
	err = offlineRows(rows, func() error {
		var node OfflineNode
		if err := rows.Scan(&node.Node, &node.Seen, &node.Name); err != nil {
			return err
		}
		nodes = append(nodes, node)
		return nil
	})
	return nodes, err
}

// OfflineTasks returns open tasks assigned to the node.
func OfflineTasks(q *sql.DB, node string) ([]int64, error) {
	rows, err := q.QueryContext(context.Background(), string(sqltext.SQL("SELECT t.id FROM tasks t WHERE ")+db.EffectiveTaskDeviceSQL()+" = ? AND t.done_evidence IS NULL AND t.discarded_by IS NULL"), "", node)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func offlineRows(rows *sql.Rows, read func() error) error {
	for rows.Next() {
		if err := read(); err != nil {
			return err
		}
	}
	return rows.Err()
}

// OtherNodes reports whether the board knows another node.
func OtherNodes(q *sql.DB, self string) (bool, error) {
	var others bool
	err := q.QueryRowContext(context.Background(), "SELECT EXISTS(SELECT 1 FROM nodes WHERE id != ?)", self).Scan(&others)
	return others, err
}
