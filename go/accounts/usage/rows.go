package usage

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
)

// AccountKeys are the per-account settings, by the prefix Config keys them under (prefix + account name) and the accounts column
// that holds them. They come from the account's row, never from config.yaml.
var AccountKeys = []struct {
	Prefix string
	Column sqltext.SQL
}{
	{"label_", "label"}, {"paused_", "paused"},
	{"usage_recover_", "usage_recover"}, {"month_cycle_", "month_cycle"}, {"sub_end_", "sub_end"}, {"plan_fee_", "plan_fee"},
}

// toolMarkPrefix keys, in Config, the tool of an account whose label another account of a different tool shares.
const toolMarkPrefix = "toolmark_"

// AccountSetting is the account and column a per-account Config key is held in; acct is "" for any other key.
func AccountSetting(k string) (acct, col string) {
	for _, a := range AccountKeys {
		if strings.HasPrefix(k, a.Prefix) {
			return strings.TrimPrefix(k, a.Prefix), string(a.Column)
		}
	}
	return "", ""
}

func prefixOf(col string) string {
	for _, a := range AccountKeys {
		if string(a.Column) == col {
			return a.Prefix
		}
	}
	return ""
}

// withAccountRows drops the per-account keys config.yaml may hold and puts in each account row's settings in their place. A home
// with no database yet has no rows; a database that cannot be read is an error, with m holding no account's settings.
func withAccountRows(home string, m Config) (Config, error) {
	for k := range m {
		if acct, _ := AccountSetting(k); acct != "" {
			delete(m, k)
		}
	}
	d, err := store.SharedIfThere(paths.DBFile(home))
	if d == nil || err != nil {
		return m, err
	}
	rows, err := ReadAccountRows(d)
	if err != nil {
		return m, err
	}
	labels := map[string]string{}
	for name, set := range rows {
		labels[name] = name
		for col, v := range set {
			m[prefixOf(col)+name] = v
		}
		if l, ok := set["label"].(string); ok && strings.TrimSpace(l) != "" {
			labels[name] = l
		}
	}
	for acct, tool := range team.ToolMarks(labels, func(a string) string { return team.AccountVendor(home, a) }) {
		m[toolMarkPrefix+acct] = tool
	}
	return m, nil
}

// ReadAccountRows is each account's settings that are not the default, by account name and column, as Config holds them: a bool
// column as a bool, an integer as int64, text as a string. A false paused is the default and left out.
func ReadAccountRows(q interface {
	Query(string, ...any) (*sql.Rows, error)
}) (map[string]map[string]any, error) {
	rows, err := q.Query("SELECT name, label, paused, usage_recover, month_cycle, sub_end, plan_fee FROM accounts")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]map[string]any{}
	for rows.Next() {
		var name string
		var label, subEnd sql.NullString
		var recover, cycle sql.NullInt64
		var fee sql.NullFloat64
		var paused bool
		if err := rows.Scan(&name, &label, &paused, &recover, &cycle, &subEnd, &fee); err != nil {
			return nil, err
		}
		set := map[string]any{}
		if label.Valid {
			set["label"] = label.String
		}
		if paused {
			set["paused"] = true
		}
		if recover.Valid {
			set["usage_recover"] = recover.Int64 != 0
		}
		if cycle.Valid {
			set["month_cycle"] = cycle.Int64 != 0
		}
		if subEnd.Valid {
			set["sub_end"] = subEnd.String
		}
		if fee.Valid {
			set["plan_fee"] = fee.Float64
		}
		out[name] = set
	}
	return out, rows.Err()
}

// SetAccount writes the account's settings by column (one of AccountKeys'), a nil value back to the default, in one statement that
// makes its row (owned by the install's owner) when it has none. A column or value of the wrong kind is an error and writes nothing.
func SetAccount(q actor.Q, name string, set map[string]any) error {
	cols, vals := []sqltext.SQL{}, []any{}
	for col, v := range set {
		if _, err := columnValue(col, v); err != nil {
			return fmt.Errorf("account %s: %w", name, err)
		}
	}
	for _, key := range AccountKeys { // the column text is the fixed one of the key, not the caller's
		if v, ok := set[string(key.Column)]; ok {
			sv, _ := columnValue(string(key.Column), v)
			cols, vals = append(cols, key.Column), append(vals, sv)
		}
	}
	owner, err := actor.Owner(q)
	if err != nil {
		return err
	}
	update := sqltext.SQL("NOTHING")
	if len(cols) > 0 {
		sets := make([]sqltext.SQL, len(cols))
		for i, c := range cols {
			sets[i] = c + " = excluded." + c
		}
		update = "UPDATE SET " + sqltext.Join(sets, ", ")
	}
	all := append([]sqltext.SQL{"name", "owner", "created_at"}, cols...)
	_, err = q.Exec(string("INSERT INTO accounts("+sqltext.Join(all, ", ")+") VALUES("+sqltext.Marks(len(all))+") ON CONFLICT(name) DO "+update),
		append([]any{name, owner, db.Now()}, vals...)...)
	return err
}

// columnValue is v as col stores it: text for label and sub_end, a number of at least 0 for plan_fee, 0 or 1 for the flags;
// nil is NULL but for paused, whose default is 0.
func columnValue(col string, v any) (any, error) {
	if prefixOf(col) == "" {
		return nil, fmt.Errorf("no account setting %q", col)
	}
	if v == nil {
		if col == "paused" {
			return 0, nil
		}
		return nil, nil
	}
	switch col {
	case "label", "sub_end":
		if s, ok := v.(string); ok {
			return s, nil
		}
	case "plan_fee":
		if f, ok := num(v); ok && f >= 0 && f <= MaxFee {
			return f, nil
		}
	default:
		if b, ok := v.(bool); ok {
			return map[bool]int{true: 1, false: 0}[b], nil
		}
	}
	return nil, fmt.Errorf("%s cannot be %v (%T)", col, v, v)
}
