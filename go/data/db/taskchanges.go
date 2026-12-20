package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
)

// RecordedChange is a task's change as the daemon read it at a finish (task_changes and task_change_commits): the folder it was read in,
// its branch, base, tip, content id (the patch-id of base..tip) and commits, oldest first.
type RecordedChange struct {
	Task                             int64
	Repo, Branch, Base, Tip, Content string
	Commits                          []gitrun.AuthoredCommit
}

// RecordTaskChange keeps c as its task's change, in place of the one recorded before.
func RecordTaskChange(q Q, c RecordedChange, at int64) error {
	if _, err := q.Exec("DELETE FROM task_change_commits WHERE task_id = ?", c.Task); err != nil {
		return err
	}
	if _, err := q.Exec("INSERT OR REPLACE INTO task_changes(task_id, repo, branch, base, tip, content, at) VALUES(?, ?, ?, ?, ?, ?, ?)",
		c.Task, c.Repo, c.Branch, c.Base, c.Tip, c.Content, at); err != nil {
		return err
	}
	for _, k := range c.Commits {
		if _, err := q.Exec("INSERT OR IGNORE INTO task_change_commits(task_id, sha, author_date, author_email, subject) VALUES(?, ?, ?, ?, ?)",
			c.Task, k.SHA, k.Key.Date, k.Key.Email, k.Subject); err != nil {
			return err
		}
	}
	return recordTaskBranch(q, c, at)
}

// TaskChangeOf is task tid's recorded change; nil when none was recorded.
func TaskChangeOf(q Q, tid int64) (*RecordedChange, error) {
	c := RecordedChange{Task: tid}
	err := q.QueryRow("SELECT repo, branch, base, tip, content FROM task_changes WHERE task_id = ?", tid).Scan(&c.Repo, &c.Branch, &c.Base, &c.Tip, &c.Content)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	rows, err := q.Query("SELECT sha, author_date, author_email, subject FROM task_change_commits WHERE task_id = ? ORDER BY author_date, rowid", tid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var k gitrun.AuthoredCommit
		if err := rows.Scan(&k.SHA, &k.Key.Date, &k.Key.Email, &k.Subject); err != nil {
			return nil, err
		}
		c.Commits = append(c.Commits, k)
	}
	return &c, rows.Err()
}

// RecordedKeys are the author keys of each of tids' recorded commits; a task with none is left out.
func RecordedKeys(q Q, tids []int64) (map[int64][]gitrun.AuthorKey, error) {
	out := map[int64][]gitrun.AuthorKey{}
	if len(tids) == 0 {
		return out, nil
	}
	args := make([]any, len(tids))
	for i, t := range tids {
		args[i] = t
	}
	rows, err := q.Query("SELECT task_id, author_date, author_email FROM task_change_commits WHERE task_id IN (?"+strings.Repeat(", ?", len(tids)-1)+")", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var k gitrun.AuthorKey
		if err := rows.Scan(&tid, &k.Date, &k.Email); err != nil {
			return nil, err
		}
		out[tid] = append(out[tid], k)
	}
	return out, rows.Err()
}

// TasksByAuthor are the tasks whose recorded change holds a commit of each of keys, by its author key, lowest first; a key no
// recorded change holds is left out.
func TasksByAuthor(q Q, keys []gitrun.AuthorKey) (map[gitrun.AuthorKey][]int64, error) {
	out, seen := map[gitrun.AuthorKey][]int64{}, map[gitrun.AuthorKey]bool{}
	for _, k := range keys {
		if seen[k] {
			continue
		}
		seen[k] = true
		tids, err := tasksOfAuthor(q, k)
		if err != nil {
			return nil, err
		}
		if len(tids) > 0 {
			out[k] = tids
		}
	}
	return out, nil
}

func tasksOfAuthor(q Q, k gitrun.AuthorKey) ([]int64, error) {
	rows, err := q.Query("SELECT DISTINCT task_id FROM task_change_commits WHERE author_date = ? AND author_email = ? ORDER BY task_id", k.Date, k.Email)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var tids []int64
	for rows.Next() {
		var tid int64
		if err := rows.Scan(&tid); err != nil {
			return nil, err
		}
		tids = append(tids, tid)
	}
	return tids, rows.Err()
}

// OthersCommit is whether commit c is another task's: one recorded for a task other than tid, by its author key, and not for tid too.
func OthersCommit(q Q, tid int64, c gitrun.AuthoredCommit) (bool, error) {
	var others, own int
	err := q.QueryRow("SELECT COALESCE(SUM(task_id != ?), 0), COALESCE(SUM(task_id = ?), 0) FROM task_change_commits WHERE author_date = ? AND author_email = ?",
		tid, tid, c.Key.Date, c.Key.Email).Scan(&others, &own)
	return others > 0 && own == 0, err
}

// RecordedWorktree is the worktree column of agent's state row: where its session runs, as the launch recorded it; "" for none.
func RecordedWorktree(q Q, agent string) (string, error) {
	var recorded sql.NullString
	err := q.QueryRow("SELECT worktree FROM agent_state WHERE agent = ?", agent).Scan(&recorded)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return recorded.String, err
}

// TaskUnrecorded is whether task tid exists and has no change recorded.
func TaskUnrecorded(q Q, tid int64) (bool, error) {
	var task, recorded int
	err := q.QueryRow("SELECT (SELECT COUNT(*) FROM tasks WHERE id = ?), (SELECT COUNT(*) FROM task_changes WHERE task_id = ?)", tid, tid).Scan(&task, &recorded)
	return task > 0 && recorded == 0, err
}

// StoryBranch is the branch a story's sub-task is committed on: <assignee>-<the first words of its title>, by the name of the agent that
// owns it, so it follows a new assignee, made unique among taken (the repo's branches) with a number after it; "" for a task not opened
// as a draft or not owned by an agent.
func StoryBranch(q Q, tid int64, taken func(string) bool) (string, error) {
	if draft, err := OpenedAsDraft(q, tid); err != nil || !draft {
		return "", err
	}
	var name, title string
	err := q.QueryRow("SELECT a.name, t.title FROM tasks t JOIN agents a ON 'a' || a.id = t.owner WHERE t.id = ?", tid).Scan(&name, &title)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	} else if err != nil {
		return "", err
	}
	base := name
	if w := titleWords(title, 4); w != "" {
		base += "-" + w
	}
	branch := base
	for n := 2; taken != nil && taken(branch); n++ {
		branch = base + "-" + itoa(int64(n))
	}
	return branch, nil
}

// titleWords are the first n words of title, lower case, of letters and digits only, joined by "-".
func titleWords(title string, n int) string {
	var words []string
	for _, w := range strings.FieldsFunc(strings.ToLower(title), func(r rune) bool { return (r < 'a' || r > 'z') && (r < '0' || r > '9') }) {
		if len(words) == n {
			break
		}
		words = append(words, w)
	}
	return strings.Join(words, "-")
}
