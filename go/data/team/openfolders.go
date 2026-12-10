package team

import "github.com/handline/handline/go/data/db"

// OpenFolders are the folders a person opens files in by path: every workspace's folders, ~ expanded, and every worktree the pool keeps.
func OpenFolders(q db.Q) ([]string, error) {
	rows, err := q.Query("SELECT folder, added_folders FROM workspaces")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var folder, added string
		if err := rows.Scan(&folder, &added); err != nil {
			return nil, err
		}
		fs, err := FoldersOf(folder, added)
		if err != nil {
			return nil, err
		}
		for _, f := range fs {
			out = append(out, expandUser(f))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	wts, err := q.Query("SELECT path FROM worktree_folders")
	if err != nil {
		return nil, err
	}
	defer wts.Close()
	for wts.Next() {
		var p string
		if err := wts.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, wts.Err()
}
