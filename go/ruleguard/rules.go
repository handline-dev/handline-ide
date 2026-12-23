//go:build ruleguard

// Rules for gocritic's ruleguard check (go/.golangci.yml).
package ruleguard

import "github.com/quasilyte/go-ruleguard/dsl"

// A bare true or false among two or more arguments says nothing at the call site, as in the app's lint
// (packages/config/eslint/readability.js). Where the bool is the value being stored, it is not a flag.
func bareBool(m dsl.Matcher) {
	m.Match(`$f(true, $_, $*_)`, `$f(false, $_, $*_)`, `$f($_, $*_, true, $*_)`, `$f($_, $*_, false, $*_)`).
		Where(!m["f"].Text.Matches(`^(append|context\.WithValue)$|\.(Store|Swap|CompareAndSwap|LoadOrStore)$`)).
		Report(`name a boolean argument: a named const or an options struct`)
}

// Query text is written in the code: a constant, or string(x) with x a sqltext.SQL. A value joined into a query is the way in for
// injection, and the type makes the join visible at the call. Only the sqltext package converts run-time text.
// Any receiver is checked: a narrow interface or a helper (storetest.Exec) takes query text too, and every method named Exec, Query
// or QueryRow in the tree is a SQL one; a package function (syscall.Exec) is not, and nor is a call on a database/sql/driver value,
// which is the layer below: a test driver that wraps another passes on the text it was given.
func queryText(m dsl.Matcher) {
	notDriver := func(v dsl.Var) bool {
		return !v.Type.Is("driver.Conn") && !v.Type.Is("driver.ConnPrepareContext") && !v.Type.Is("driver.QueryerContext") &&
			!v.Type.Is("driver.ExecerContext") && !v.Type.Is("driver.Queryer") && !v.Type.Is("driver.Execer")
	}
	m.Match(`$q.Exec($query, $*_)`, `$q.Query($query, $*_)`, `$q.QueryRow($query, $*_)`, `$q.Prepare($query)`).
		Where(!m["q"].Object.Is("PkgName") && notDriver(m["q"]) && m["query"].Type.Is("string") && !m["query"].Const &&
			!(m["query"].Node.Is("CallExpr") && m["query"].Text.Matches(`^string\(`))).
		Report(`query text must be a constant or string(sqltext.SQL): a value is passed as an argument, not joined in`)
	m.Match(`$q.ExecContext($_, $query, $*_)`, `$q.QueryContext($_, $query, $*_)`, `$q.QueryRowContext($_, $query, $*_)`, `$q.PrepareContext($_, $query)`).
		Where(notDriver(m["q"]) && m["query"].Type.Is("string") && !m["query"].Const &&
			!(m["query"].Node.Is("CallExpr") && m["query"].Text.Matches(`^string\(`))).
		Report(`query text must be a constant or string(sqltext.SQL): a value is passed as an argument, not joined in`)
}

func queryTextConversion(m dsl.Matcher) {
	m.Match(
		`$q.Exec(string($x), $*_)`, `$q.Query(string($x), $*_)`, `$q.QueryRow(string($x), $*_)`, `$q.Prepare(string($x))`,
		`$q.ExecContext($_, string($x), $*_)`, `$q.QueryContext($_, string($x), $*_)`, `$q.QueryRowContext($_, string($x), $*_)`, `$q.PrepareContext($_, string($x))`).
		Where(!m["x"].Const && m["x"].Type.Is("string")).
		Report(`string(x) in a query must be of type sqltext.SQL`)
}

// Only the sqltext package turns run-time text into SQL; anywhere else a conversion is a value on its way into a query.
func sqlConversion(m dsl.Matcher) {
	m.Match(`sqltext.SQL($x)`).
		Where(!m["x"].Const).
		Report(`sqltext.SQL($x) of run-time text: pass the value as a ? argument, or build the text from constants and sqltext helpers`)
}
