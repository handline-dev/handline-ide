package db

import (
	"database/sql"
	"errors"
	"strings"

	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
)

// RecordedChange is a task's change as the daemon read it at a finish (task_changes and task_change_commits): the folder it was read in,
// its branch, base, tip, content id (the patch-id of base..tip) and commits, oldest first.
type RecordedChange struct {
	Task                             int64
	Repo, Branch, Base, Tip, Content string
	Commits                          []gitrun.AuthoredCommit
	// BranchOnly keeps the branch and its tip among the task's branches and no change: a handoff that is no finish leaves the branch known
	// to its task, so a folder on it is judged by what the task became.
	BranchOnly bool
}

// RecordTaskChange keeps c as its task's change, in place of the one recorded before.
func RecordTaskChange(q Q, c RecordedChange, at int64) error {
	if c.BranchOnly {
		return recordTaskBranch(q, c, at)
	}
	if _, err := q.Exec("DELETE FROM task_change_commits WHERE task_id = ?", c.Task); err != nil {
		return err
	}
	if _, err := q.Exec("INSERT OR REPLACE INTO task_changes(task_id, repo, branch, base, tip, content, at) VALUES(?, ?, ?, ?, ?, ?, ?)",
		c.Task, c.Repo, c.Branch, c.Base, c.Tip, c.Content, at); err != nil {
		return err
	}
	for _, k := range c.Commits {
		notes := make([]string, len(k.Notes))
		for i, n := range k.Notes {
			notes[i] = n.Kind + ": " + n.Sentence
		}
		if _, err := q.Exec("INSERT OR IGNORE INTO task_change_commits(task_id, sha, author_date, author_email, subject, release_notes) VALUES(?, ?, ?, ?, ?, ?)",
			c.Task, k.SHA, k.Key.Date, k.Key.Email, k.Subject, strings.Join(notes, "\n")); err != nil {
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

// RecordedCommits are each of tids' recorded commits; a task with none is left out.
func RecordedCommits(q Q, tids []int64) (map[int64][]gitrun.AuthoredCommit, error) {
	out := map[int64][]gitrun.AuthoredCommit{}
	if len(tids) == 0 {
		return out, nil
	}
	args := make([]any, len(tids))
	for i, t := range tids {
		args[i] = t
	}
	rows, err := q.Query(string("SELECT task_id, sha, author_date, author_email, subject FROM task_change_commits WHERE task_id IN ("+sqltext.Marks(len(tids))+")"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var c gitrun.AuthoredCommit
		if err := rows.Scan(&tid, &c.SHA, &c.Key.Date, &c.Key.Email, &c.Subject); err != nil {
			return nil, err
		}
		out[tid] = append(out[tid], c)
	}
	return out, rows.Err()
}

// ReleaseNotes are the release notes of each of tids' recorded commits, oldest commit first; a task with none is left out.
func ReleaseNotes(q Q, tids []int64) (map[int64][]gitrun.ReleaseNote, error) {
	out := map[int64][]gitrun.ReleaseNote{}
	if len(tids) == 0 {
		return out, nil
	}
	args := make([]any, len(tids))
	for i, t := range tids {
		args[i] = t
	}
	rows, err := q.Query(string("SELECT task_id, release_notes FROM task_change_commits WHERE release_notes != '' AND task_id IN ("+sqltext.Marks(len(tids))+") ORDER BY author_date, rowid"), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var tid int64
		var notes string
		if err := rows.Scan(&tid, &notes); err != nil {
			return nil, err
		}
		for _, line := range strings.Split(notes, "\n") {
			if n, ok := gitrun.ParseReleaseNote(line); ok {
				out[tid] = append(out[tid], n)
			}
		}
	}
	return out, rows.Err()
}

// TasksOfCommits are the tasks whose recorded change holds each of commits, by its sha: by the recorded sha while a commit has it, else
// by the author key and subject of a rewritten one (gitrun.Matched), never by the key alone, which commits of different tasks made in
// the same second share. A commit no recorded change holds is left out.
func TasksOfCommits(q Q, commits []gitrun.AuthoredCommit) (map[string][]int64, error) {
	var recorded []gitrun.AuthoredCommit
	var tasks []int64
	seen := map[gitrun.AuthorKey]bool{}
	for _, c := range commits {
		if seen[c.Key] {
			continue
		}
		seen[c.Key] = true
		if err := recordedOfAuthor(q, c.Key, &recorded, &tasks); err != nil {
			return nil, err
		}
	}
	return gitrun.TasksOfMatched(recorded, tasks, commits), nil
}

func recordedOfAuthor(q Q, k gitrun.AuthorKey, recorded *[]gitrun.AuthoredCommit, tasks *[]int64) error {
	rows, err := q.Query("SELECT task_id, sha, subject FROM task_change_commits WHERE author_date = ? AND author_email = ?", k.Date, k.Email)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		c := gitrun.AuthoredCommit{Key: k}
		var tid int64
		if err := rows.Scan(&tid, &c.SHA, &c.Subject); err != nil {
			return err
		}
		*recorded, *tasks = append(*recorded, c), append(*tasks, tid)
	}
	return rows.Err()
}

// OthersCommit is whether commit c is another task's: recorded for a task other than tid, and not for tid too, by its sha, or, when
// no task recorded that sha (a rewrite gave it a new one), by its author key and subject (gitrun.Matched).
func OthersCommit(q Q, tid int64, c gitrun.AuthoredCommit) (bool, error) {
	var bySHA, ownBySHA, bySubject, ownBySubject int
	// a recorded sha has the commit's own key: one read by the key's index answers both
	err := q.QueryRow(`SELECT COALESCE(SUM(sha = ? AND task_id != ?), 0), COALESCE(SUM(sha = ? AND task_id = ?), 0),
		COALESCE(SUM(subject = ? AND task_id != ?), 0), COALESCE(SUM(subject = ? AND task_id = ?), 0)
		FROM task_change_commits WHERE author_date = ? AND author_email = ?`,
		c.SHA, tid, c.SHA, tid, c.Subject, tid, c.Subject, tid, c.Key.Date, c.Key.Email).Scan(&bySHA, &ownBySHA, &bySubject, &ownBySubject)
	if bySHA+ownBySHA > 0 {
		return bySHA > 0 && ownBySHA == 0, err
	}
	return bySubject > 0 && ownBySubject == 0, err
}

// OtherCommitTask names a task which recorded a commit already known to belong elsewhere.
func OtherCommitTask(q Q, tid int64, c gitrun.AuthoredCommit) (int64, error) {
	var task int64
	err := q.QueryRow(`SELECT task_id FROM task_change_commits WHERE task_id != ? AND author_date = ? AND author_email = ?
		AND (sha = ? OR subject = ?) ORDER BY (sha = ?) DESC, task_id LIMIT 1`,
		tid, c.Key.Date, c.Key.Email, c.SHA, c.Subject, c.SHA).Scan(&task)
	return task, err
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
