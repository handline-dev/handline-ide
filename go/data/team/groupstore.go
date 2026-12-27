package team

import (
	"encoding/json"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// How a workspace's groups (groups.go) are kept: the tables groups and agent_group_changes, and agents.group.

// Groups is workspace ws's groups in their order.
func Groups(q db.Q, ws int64) ([]Group, error) {
	all, err := AllGroups(q)
	return all[ws], err
}

// AllGroups is each workspace's groups in their order, by workspace id.
func AllGroups(q db.Q) (map[int64][]Group, error) {
	out := map[int64][]Group{}
	err := eachRow(q, func(scan func(...any) error) error {
		var ws int64
		var g Group
		err := scan(&ws, &g.ID, &g.Name, &g.place)
		out[ws] = append(out[ws], g)
		return err
	}, "SELECT workspace, id, name, place FROM agent_groups ORDER BY workspace, place, id")
	return out, err
}

// eachRow calls f with the scan of each row query reads.
func eachRow(q db.Q, f func(scan func(...any) error) error, query sqltext.SQL, args ...any) error {
	rows, err := q.Query(string(query), args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := f(rows.Scan); err != nil {
			return err
		}
	}
	return rows.Err()
}

// loadGrouping is workspace ws's groups and standing agents as kept.
func loadGrouping(q db.Q, ws int64) (grouping, error) {
	g := grouping{groups: map[int64]groupAt{}, in: map[int64]int64{}, names: map[int64]string{}}
	groups, err := Groups(q, ws)
	if err != nil {
		return g, err
	}
	for _, t := range groups {
		g.groups[t.ID] = groupAt{t.Name, t.place}
	}
	return g, eachRow(q, func(scan func(...any) error) error {
		var id, in int64
		var name string
		err := scan(&id, &name, &in)
		g.in[id], g.names[id] = in, name
		return err
	}, "SELECT id, name, COALESCE(agent_group, 0) FROM agents WHERE workspace = ? AND hired_from IS NULL", ws)
}

// nextGroupID is the id the next group gets: never one a group had before, since a change kept may name that one.
func nextGroupID(q db.Q) (int64, error) {
	var id int64
	err := q.QueryRow("SELECT COALESCE((SELECT seq FROM sqlite_sequence WHERE name = 'agent_groups'), 0) + 1").Scan(&id)
	return id, err
}

// keepGroups writes what t changed and keeps c as the change that made it; c as it is when t changed nothing.
func keepGroups(q db.Q, ws int64, t groupTouches, c GroupChange) (GroupChange, error) {
	if t.none() {
		return c, nil
	}
	for _, x := range t.Groups {
		if x.After == nil { // first, so a name it frees can be taken
			if _, err := q.Exec("DELETE FROM agent_groups WHERE id = ?", x.ID); err != nil {
				return c, err
			}
		}
	}
	for _, x := range t.Groups {
		if x.After == nil {
			continue
		}
		if _, err := q.Exec(`INSERT INTO agent_groups(id, workspace, name, place) VALUES(?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET name = excluded.name, place = excluded.place`, x.ID, ws, x.After.Name, x.After.Place); err != nil {
			return c, err
		}
	}
	for _, x := range t.Agents {
		if _, err := q.Exec("UPDATE agents SET agent_group = NULLIF(?, 0) WHERE id = ?", x.After, x.ID); err != nil {
			return c, err
		}
	}
	raw, err := json.Marshal(t)
	if err != nil {
		return c, err
	}
	res, err := q.Exec("INSERT INTO agent_group_changes(workspace, by, at, op, what, touched, said, undoes) VALUES(?, ?, ?, ?, ?, ?, ?, NULLIF(?, 0))",
		ws, c.By, c.At, c.Op, c.What, string(raw), c.Said, c.Undoes)
	if err != nil {
		return c, err
	}
	if c.ID, err = res.LastInsertId(); err != nil || c.Undoes == 0 {
		return c, err
	}
	_, err = q.Exec("UPDATE agent_group_changes SET undone_by = ? WHERE id = ?", c.ID, c.Undoes)
	return c, err
}

// GroupChanges is workspace ws's last limit changes to its groups, newest first.
func GroupChanges(q db.Q, ws int64, limit int) ([]GroupChange, error) {
	var out []GroupChange
	err := eachRow(q, func(scan func(...any) error) error {
		var c GroupChange
		err := scan(&c.ID, &c.By, &c.At, &c.Op, &c.What, &c.Said, &c.Undoes, &c.UndoneBy)
		out = append(out, c)
		return err
	}, `SELECT id, by, at, op, what, said, COALESCE(undoes, 0), COALESCE(undone_by, 0) FROM agent_group_changes
		WHERE workspace = ? ORDER BY id DESC LIMIT ?`, ws, limit)
	return out, err
}

// dropEmptyGroups takes away each group of ws whose last agent has left the roster.
func dropEmptyGroups(q db.Q, ws int64) error {
	_, err := q.Exec("DELETE FROM agent_groups WHERE workspace = ? AND NOT EXISTS (SELECT 1 FROM agents WHERE agent_group = agent_groups.id)", ws)
	return err
}
