package settingsreg

import (
	"slices"

	"github.com/handline/handline/go/data/team"
)

// Widens is whether changing d from old to next widens what an agent may do: the one change an agent makes only with the founder's OK.
// Every other change of every setting is an agent's to make.
func (d Def) WidensFrom(old, next any) bool {
	if Same(old, next) {
		return false
	}
	switch d.Widens {
	case Off:
		return old == true && next != true
	case Raise:
		return rank(d, next) > rank(d, old)
	case Add:
		if d.store == storeRule { // a rule's empty list is no rule: every entry allowed
			o, _ := asList(old)
			n, _ := asList(next)
			if len(n) == 0 {
				return len(o) > 0
			}
			if len(o) == 0 {
				return false
			}
		}
		return len(added(d, old, next)) > 0
	case Remove:
		return len(added(d, next, old)) > 0
	case Any:
		return true
	}
	return false
}

// rank is v's place in d's choices, weakest first; no value is above every choice (no cap, or the strongest default).
func rank(d Def, v any) int {
	s, _ := v.(string)
	if i := slices.Index(d.Choices, s); i >= 0 {
		return i
	}
	return len(d.Choices)
}

// added are next's entries old does not have: list entries, or for a sandbox allow list its kind and value.
func added(d Def, old, next any) []string {
	entries := func(v any) []string {
		if d.Key == "sandbox_allow" {
			text, _ := v.(string)
			var out []string
			for _, e := range team.SandboxEntries(team.Config{"sandbox_allow": text}) {
				out = append(out, e.Kind+" "+e.Value)
			}
			return out
		}
		l, _ := asList(v)
		return l
	}
	have := entries(old)
	var out []string
	for _, e := range entries(next) {
		if !slices.Contains(have, e) {
			out = append(out, e)
		}
	}
	return out
}
