package team

import (
	"database/sql"
	"strings"

	"github.com/handline/handline/go/data/db"
)

// ToolMarks is, for each account whose label is also another account's of a different tool, that account's tool as a person knows it
// ("Claude Code", "Codex"). labels holds every account's label (its key when it has none). An account whose label is its own, or
// shared only with accounts of its own tool, is left out: its label already says which it is.
func ToolMarks(labels map[string]string, vendorOf func(acct string) string) map[string]string {
	vendors := map[string]map[string]bool{}
	for acct, label := range labels {
		k := strings.ToLower(strings.TrimSpace(label))
		if vendors[k] == nil {
			vendors[k] = map[string]bool{}
		}
		vendors[k][vendorOf(acct)] = true
	}
	out := map[string]string{}
	for acct, label := range labels {
		if len(vendors[strings.ToLower(strings.TrimSpace(label))]) > 1 {
			out[acct] = ToolTitle(vendorOf(acct))
		}
	}
	return out
}

// WithTool is name with the tool after it when the tool is not "".
func WithTool(name, tool string) string {
	if tool == "" {
		return name
	}
	return name + " (" + tool + ")"
}

// AccountName is AccountLabel for a sentence: the label, with the account's tool after it when another account of a different tool
// has the same label, so the line does not read as one account.
func AccountName(q db.Q, home, acct string) string {
	label := AccountLabel(q, acct)
	rows, err := q.Query("SELECT name, label FROM accounts")
	if err != nil {
		return label
	}
	defer rows.Close()
	labels := map[string]string{}
	for rows.Next() {
		var name string
		var l sql.NullString
		if rows.Scan(&name, &l) != nil {
			return label
		}
		labels[name] = name
		if strings.TrimSpace(l.String) != "" {
			labels[name] = l.String
		}
	}
	if rows.Err() != nil {
		return label
	}
	if _, ok := labels[acct]; !ok {
		return label
	}
	return WithTool(label, ToolMarks(labels, func(a string) string { return AccountVendor(home, a) })[acct])
}
