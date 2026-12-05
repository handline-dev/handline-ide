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
