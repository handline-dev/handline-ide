package team

import (
	"encoding/json"
	"maps"

	"github.com/handline/handline/go/data/db"
)

// Whose is whose machine a node is to FoldersOn and KeepOrigins: the master's own also holds the workspaces named on no machine.
type Whose bool

const (
	Lent       Whose = false
	MastersOwn Whose = true
)

// FoldersOn are the folders (main and added) of the workspaces on machine node, the master's own also holding those with none
// named: the folders whose origins that machine reports.
func FoldersOn(q db.Q, node string, whose Whose) ([]string, error) {
	ws, err := originRows(q, node, whose)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, w := range ws {
		out = append(out, w.folders...)
	}
	return out, nil
}

// KeepOrigins keeps what machine node says each of its workspaces' folders is cloned from (got, by folder; "" for none): a folder
// got does not name keeps what was kept, and a folder no longer the workspace's is dropped. A row is written only when it changes.
func KeepOrigins(q db.Q, node string, whose Whose, got map[string]string) error {
	ws, err := originRows(q, node, whose)
	if err != nil {
		return err
	}
	for _, w := range ws {
		next := map[string]string{}
		for _, f := range w.folders {
			url, said := got[f]
			if !said {
				url = w.origins[f]
			}
			if url != "" {
				next[f] = url
			}
		}
		if maps.Equal(next, w.origins) {
			continue
		}
		b, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if _, err := q.Exec("UPDATE workspaces SET origins = ? WHERE id = ?", string(b), w.id); err != nil {
			return err
		}
	}
	return nil
}

// OriginsOf is what each of workspace id's folders is cloned from, by folder, as its machine last said.
func OriginsOf(q db.Q, id int64) (map[string]string, error) {
	var raw string
	if err := q.QueryRow("SELECT origins FROM workspaces WHERE id = ?", id).Scan(&raw); err != nil {
		return nil, err
	}
	out := map[string]string{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]string{}, nil
	}
	return out, nil
}

type originRow struct {
	id      int64
	folders []string
	origins map[string]string
}

func originRows(q db.Q, node string, whose Whose) ([]originRow, error) {
	rs, err := q.Query("SELECT id, folder, added_folders, origins FROM workspaces WHERE machine = ? OR (? AND COALESCE(machine, '') = '')",
		node, whose)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []originRow
	for rs.Next() {
		var w originRow
		var folder, added, raw string
		if err := rs.Scan(&w.id, &folder, &added, &raw); err != nil {
			return nil, err
		}
		if w.folders, err = FoldersOf(folder, added); err != nil {
			continue
		}
		w.origins = map[string]string{}
		_ = json.Unmarshal([]byte(raw), &w.origins)
		out = append(out, w)
	}
	return out, rs.Err()
}
