package db

import (
	"database/sql"
	"fmt"
	"regexp"
	"strconv"
)

var (
	taskRef = regexp.MustCompile(`\bT([1-9][0-9]*)\b`)
	code    = regexp.MustCompile("(?s)```.*?```|`[^`\n]*`") // code is not a reference
)

// MissingTaskRef is the refusal for text that names a task (T<n>) that does not exist, with the newest task's number; "" when every
// one it names exists.
func MissingTaskRef(q Q, text string) (string, error) {
	for _, m := range taskRef.FindAllStringSubmatch(code.ReplaceAllString(text, " "), -1) {
		n, err := strconv.ParseInt(m[1], 10, 64)
		if err != nil {
			n = -1 // past any task number
		}
		var one int
		switch err := q.QueryRow("SELECT 1 FROM tasks WHERE id = ?", n).Scan(&one); err {
		case nil:
			continue
		case sql.ErrNoRows:
		default:
			return "", err
		}
		var newest sql.NullInt64
		if err := q.QueryRow("SELECT MAX(id) FROM tasks").Scan(&newest); err != nil {
			return "", err
		}
		return fmt.Sprintf("not sent: there is no task T%s (the newest is T%d). Name a task by the number a command printed; "+
			"to tell the owner about a task you open, give hl task new --say '<text>'", m[1], newest.Int64), nil
	}
	return "", nil
}
