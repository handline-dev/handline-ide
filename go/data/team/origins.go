package team

import (
	"encoding/json"
	"maps"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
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
	return keepByFolder(q, node, whose, "origins", got, func(w originRow) map[string]string { return w.origins })
}

// KeepUnpushed keeps how many branches of each of node's workspaces' folders are only there (got, by folder), as KeepOrigins keeps
// origins; a count of 0 is not kept.
func KeepUnpushed(q db.Q, node string, whose Whose, got map[string]int) error {
	return keepByFolder(q, node, whose, "unpushed", got, func(w originRow) map[string]int { return w.unpushed })
}

// keepByFolder keeps got, by folder, in column of each workspace on node: the zero value is not kept.
func keepByFolder[V comparable](q db.Q, node string, whose Whose, column sqltext.SQL, got map[string]V, kept func(originRow) map[string]V) error {
	ws, err := originRows(q, node, whose)
	if err != nil {
		return err
	}
	var zero V
	for _, w := range ws {
		was := kept(w)
		next := map[string]V{}
		for _, f := range w.folders {
			v, said := got[f]
			if !said {
				v = was[f]
			}
			if v != zero {
				next[f] = v
			}
		}
		if maps.Equal(next, was) {
			continue
		}
		b, err := json.Marshal(next)
		if err != nil {
			return err
		}
		if _, err := q.Exec(string("UPDATE workspaces SET "+column+" = ? WHERE id = ?"), string(b), w.id); err != nil {
			return err
		}
	}
	return nil
}

// OriginsOf is what each of workspace id's folders is cloned from, by folder, as its machine last said.
func OriginsOf(q db.Q, id int64) (map[string]string, error) {
	return valuesOf[string](q, id, "origins")
}

// UnpushedOf is how many branches of each of workspace id's folders are only on its machine, by folder, as that machine last said.
func UnpushedOf(q db.Q, id int64) (map[string]int, error) { return valuesOf[int](q, id, "unpushed") }

func valuesOf[V any](q db.Q, id int64, column sqltext.SQL) (map[string]V, error) {
	var raw string
	if err := q.QueryRow(string("SELECT "+column+" FROM workspaces WHERE id = ?"), id).Scan(&raw); err != nil {
		return nil, err
	}
	out := map[string]V{}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return map[string]V{}, nil
	}
	return out, nil
}

type originRow struct {
	id       int64
	folders  []string
	origins  map[string]string
	unpushed map[string]int
}

func originRows(q db.Q, node string, whose Whose) ([]originRow, error) {
	rs, err := q.Query("SELECT id, folder, added_folders, origins, unpushed FROM workspaces WHERE machine = ? OR (? AND COALESCE(machine, '') = '')",
		node, whose)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	var out []originRow
	for rs.Next() {
		var w originRow
		var folder, added, raw, unpushed string
		if err := rs.Scan(&w.id, &folder, &added, &raw, &unpushed); err != nil {
			return nil, err
		}
		if w.folders, err = FoldersOf(folder, added); err != nil {
			continue
		}
		w.origins = map[string]string{}
		_ = json.Unmarshal([]byte(raw), &w.origins)
		w.unpushed = map[string]int{}
		_ = json.Unmarshal([]byte(unpushed), &w.unpushed)
		out = append(out, w)
	}
	return out, rs.Err()
}
