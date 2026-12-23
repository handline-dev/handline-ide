package supervisor

import (
	"database/sql"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
)

// The rig's tests name agents (alice, bob) and the founder (human); the daemon writes and reads keys (a1, p1). k turns a name into its
// key on the way in, and named turns keys back into names in what a test reads. Writing names out is base-v2 1c's.

var keyWord = regexp.MustCompile(`\b(a[0-9]+|p1)\b`)

var tokenWord = regexp.MustCompile(`<@([^>]+)>`)

// namer is named over home's agents.
func namer(home string) func(string) string {
	return func(s string) string {
		m := teamtest.Names(home)
		byKey := map[string]string{"p1": "human"}
		for n, k := range m {
			byKey[k] = n
		}
		s = tokenWord.ReplaceAllString(s, "$1") // <@key>, as a sentence names a who
		return keyWord.ReplaceAllStringFunc(s, func(k string) string {
			if n, ok := byKey[k]; ok {
				return n
			}
			return k
		})
	}
}

func (r *rig) k(name string) string                { return keyOf(r.t, r.home, name) }
func (r *rig) named(s string) string               { return namer(r.home)(s) }
func keyOf(t testing.TB, home, name string) string { return teamtest.Key(t, home, name) }

// namedQ is QueueDelivered read by name.
func (r *rig) namedQ(tid int64, by string, queued bool) string {
	return r.named(r.QueueDelivered(tid, by, queued))
}

// bind is q with each agent named in quotes ('bob', or "bob" in a JSON payload) bound to its key, longest names first, and 'human' to p1:
// a quoted name is a ? and a name inside a quoted JSON text is REPLACEd by its key, so no key is ever written into the text. args are
// the query's own arguments in text order; the keys are put among them where their ? falls.
func (r *rig) bind(q sqltext.SQL, args ...any) (sqltext.SQL, []any) {
	m := teamtest.Names(r.home)
	m["human"] = "p1"
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	var out []sqltext.SQL
	var bound []any
	used := 0 // the query's own arguments placed so far
	take := func(text sqltext.SQL) {
		for n := strings.Count(string(text), "?"); n > 0 && used < len(args); n-- {
			bound = append(bound, args[used])
			used++
		}
	}
	for i, part := range sqltext.Split(q, "'") {
		if i%2 == 0 {
			take(part)
			out = append(out, part)
			continue
		}
		if key, ok := m[string(part)]; ok {
			out = append(out, "?")
			bound = append(bound, key)
			continue
		}
		text := "'" + part + "'"
		for _, n := range names {
			if strings.Contains(string(part), `"`+n+`"`) {
				text = "REPLACE(" + text + ", ?, ?)"
				bound = append(bound, `"`+n+`"`, `"`+m[n]+`"`)
			}
		}
		out = append(out, text)
	}
	return sqltext.Join(out, ""), append(bound, args[used:]...)
}

func (r *rig) exec(q sqltext.SQL, args ...any) (sql.Result, error) {
	text, bound := r.bind(q, args...)
	return r.DB.Exec(string(text), bound...)
}

func (r *rig) row(q sqltext.SQL, args ...any) *sql.Row {
	text, bound := r.bind(q, args...)
	return r.DB.QueryRow(string(text), bound...)
}

func (r *rig) rows(q sqltext.SQL, args ...any) (*sql.Rows, error) {
	text, bound := r.bind(q, args...)
	return r.DB.Query(string(text), bound...)
}
