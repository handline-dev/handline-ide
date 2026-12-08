package landok

import (
	"slices"
	"strings"
	"unicode"
)

// hunk is one hunk of a git diff -U0: the lines it removes and adds, without their signs.
type hunk struct{ minus, plus []string }

// fitter judges a residual's lines against main's change between the two bases (main, its hunks by file). Each judgement says the kinds
// that kept the lines, "" for a line kept as it was. renumber is whether the residual moves a file as it was, the only case digits may
// change in.
type fitter struct {
	main     map[string][]hunk
	renumber bool
	subs     map[[2]string]bool // the substitutions main's own line pairs make, read once
}

const (
	kindSpace    = "whitespace only"
	kindRenumber = "numbers main moved"
	// maxPairs bounds how many of main's line pairs substitutions are read from; past it no more are, so a line needing one is Ready.
	maxPairs = 20000
)

// hunkFits is whether h only adapts lines to main: its removed and added lines are the same tokens but for whitespace (a re-wrap), or
// pair up one to one with each pair fitting (lineFits).
func (f *fitter) hunkFits(path string, h hunk) ([]string, bool) {
	if slices.Equal(words(strings.Join(h.minus, "\n")), words(strings.Join(h.plus, "\n"))) {
		return []string{kindSpace}, true
	}
	if len(h.minus) != len(h.plus) {
		return nil, false
	}
	var kinds []string
	for i := range h.minus {
		k, ok := f.lineFits(path, h.minus[i], h.plus[i])
		if !ok {
			return nil, false
		}
		kinds = append(kinds, k)
	}
	return kinds, true
}

// lineFits is whether got is want as main would have it: the same, the same tokens but for whitespace, with only substitutions main's
// own lines make, or, beside a moved file, with only other digits in a file main changed.
func (f *fitter) lineFits(path, want, got string) (string, bool) {
	switch {
	case want == got:
		return "", true
	case slices.Equal(words(want), words(got)):
		return kindSpace, true
	}
	if rs := regions(want, got); len(rs) > 0 && f.mainMakesAll(rs) {
		return "main's rename " + strings.TrimSpace(rs[0][0]) + " -> " + strings.TrimSpace(rs[0][1]), true
	}
	if f.renumber && len(f.main[path]) > 0 && undigit(want) == undigit(got) {
		return kindRenumber, true
	}
	return "", false
}

func (f *fitter) mainMakesAll(rs [][2]string) bool {
	if f.subs == nil {
		f.subs = mainSubstitutions(f.main)
	}
	for _, r := range rs {
		if !f.subs[r] {
			return false
		}
	}
	return true
}

// mainSubstitutions is the substitutions main makes: the regions of each removed line and the added line at its place in a hunk that
// removes and adds as many, each with a letter or digit on both sides, so no operator or bare punctuation passes as one.
func mainSubstitutions(main map[string][]hunk) map[[2]string]bool {
	out := map[[2]string]bool{}
	pairs := 0
	for _, hs := range main {
		for _, h := range hs {
			if len(h.minus) != len(h.plus) {
				continue
			}
			for i := range h.minus {
				if pairs++; pairs > maxPairs {
					return out
				}
				for _, r := range regions(h.minus[i], h.plus[i]) {
					if wordy(r[0]) && wordy(r[1]) {
						out[r] = true
					}
				}
			}
		}
	}
	return out
}

func wordy(s string) bool { return strings.ContainsFunc(s, func(r rune) bool { return class(r) == 1 }) }

// seg is a stretch of a merged file: lines merged cleanly, or a conflict block with the OK'd side's lines (ours) and main's (theirs).
type seg struct {
	block        bool
	lines        []string
	ours, theirs []string
}

// conflicts is merged, a file git merge-tree wrote with conflict markers, as its stretches.
func conflicts(merged string) []seg {
	var out []seg
	var cur *seg
	side := 0 // 0 outside a block, 1 ours, 2 the base (skipped), 3 theirs
	for _, l := range strings.Split(merged, "\n") {
		switch {
		case side == 0 && marker(l, '<'):
			out = append(out, seg{block: true})
			cur, side = &out[len(out)-1], 1
		case side == 1 && marker(l, '|'):
			side = 2
		case (side == 1 || side == 2) && l == "=======":
			side = 3
		case side == 3 && marker(l, '>'):
			side = 0
		case side == 1:
			cur.ours = append(cur.ours, l)
		case side == 3:
			cur.theirs = append(cur.theirs, l)
		case side == 0:
			if len(out) == 0 || out[len(out)-1].block {
				out = append(out, seg{})
			}
			out[len(out)-1].lines = append(out[len(out)-1].lines, l)
		}
	}
	if side != 0 {
		return nil
	}
	return out
}

func marker(l string, c byte) bool {
	m := strings.Repeat(string(c), 7)
	return l == m || strings.HasPrefix(l, m+" ")
}

// conflictFits is whether tip, a file git merge-tree left conflicts in (merged), resolves each block to main's side, the OK'd side, both
// in either order, or line by line to the token union of the two sides, every line fitting as lineFits reads it.
func (f *fitter) conflictFits(path, merged, tip string) ([]string, bool) {
	segs := conflicts(merged)
	if segs == nil {
		return nil, false
	}
	m := conflictMatch{f: f, path: path, segs: segs, tip: strings.Split(tip, "\n"), failed: map[[2]int]bool{}}
	return m.from(0, 0)
}

type conflictMatch struct {
	f      *fitter
	path   string
	segs   []seg
	tip    []string
	failed map[[2]int]bool
}

// from matches segs[si:] to tip[ti:], the kinds that kept them on success.
func (m conflictMatch) from(si, ti int) ([]string, bool) {
	if si == len(m.segs) {
		return nil, ti == len(m.tip)
	}
	if m.failed[[2]int{si, ti}] {
		return nil, false
	}
	s := m.segs[si]
	sides := []side{{s.lines, ""}}
	if s.block {
		sides = []side{{s.theirs, "a conflict taken from main's side"}, {s.ours, "a conflict taken from its own side"},
			{concat(s.ours, s.theirs), "a conflict taken from both sides"}, {concat(s.theirs, s.ours), "a conflict taken from both sides"}}
	}
	for _, side := range sides {
		if kinds, ok := m.fits(side.lines, ti, s.block); ok {
			if rest, ok := m.from(si+1, ti+len(side.lines)); ok {
				return append(append(kinds, side.kind), rest...), true
			}
		}
	}
	if s.block && len(s.ours) == len(s.theirs) && ti+len(s.ours) <= len(m.tip) {
		united := true
		for i := range s.ours {
			united = united && union(s.ours[i], s.theirs[i], m.tip[ti+i])
		}
		if united {
			if rest, ok := m.from(si+1, ti+len(s.ours)); ok {
				return append(rest, "a conflict taken as a union of both sides"), true
			}
		}
	}
	m.failed[[2]int{si, ti}] = true
	return nil, false
}

// side is what a stretch may be resolved to, and the kind that names it.
type side struct {
	lines []string
	kind  string
}

// fits is whether tip[ti:] starts with want: line for line as lineFits reads it in a conflict block (adapt), else as it is.
func (m conflictMatch) fits(want []string, ti int, adapt bool) ([]string, bool) {
	if ti+len(want) > len(m.tip) {
		return nil, false
	}
	var kinds []string
	for i, w := range want {
		k, ok := "", w == m.tip[ti+i]
		if adapt && !ok {
			k, ok = m.f.lineFits(m.path, w, m.tip[ti+i])
		}
		if !ok {
			return nil, false
		}
		kinds = append(kinds, k)
	}
	return kinds, true
}

func concat(a, b []string) []string { return append(slices.Clone(a), b...) }

// union is whether got's tokens hold a's and b's, each in its order, and nothing else: the two sides' versions of a line merged. A word
// appears no more often than on one side, a punctuation mark no more often than on both, so a merge repeats no name and adds no
// operator.
func union(a, b, got string) bool {
	ta, tb, tg := words(a), words(b), words(got)
	na, nb, ng := counts(ta), counts(tb), counts(tg)
	for t, n := range ng {
		most := na[t] + nb[t]
		if wordy(t) {
			most = max(na[t], nb[t])
		}
		if n > most {
			return false
		}
	}
	return subsequence(ta, tg) && subsequence(tb, tg)
}

func counts(ts []string) map[string]int {
	n := map[string]int{}
	for _, t := range ts {
		n[t]++
	}
	return n
}

func subsequence(a, of []string) bool {
	i := 0
	for _, t := range of {
		if i < len(a) && a[i] == t {
			i++
		}
	}
	return i == len(a)
}

// words is s's tokens without its whitespace.
func words(s string) []string {
	return slices.DeleteFunc(tokens(s), func(t string) bool { return strings.TrimSpace(t) == "" })
}

// tokens is s cut into runs of letters and digits, runs of whitespace and single other characters.
func tokens(s string) []string {
	var out []string
	rs := []rune(s)
	for i := 0; i < len(rs); {
		j := i + 1
		for kind := class(rs[i]); kind != 0 && j < len(rs) && class(rs[j]) == kind; j++ {
		}
		out = append(out, string(rs[i:j]))
		i = j
	}
	return out
}

func class(r rune) int {
	switch {
	case unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_':
		return 1
	case unicode.IsSpace(r):
		return 2
	}
	return 0
}

// commonOf is, at [i][j], how many tokens a[:i] and b[:j] share in order at most.
func commonOf(a, b []string) [][]int {
	common := make([][]int, len(a)+1)
	for i := range common {
		common[i] = make([]int, len(b)+1)
		for j := 1; i > 0 && j <= len(b); j++ {
			if a[i-1] == b[j-1] {
				common[i][j] = common[i-1][j-1] + 1
			} else {
				common[i][j] = max(common[i-1][j], common[i][j-1])
			}
		}
	}
	return common
}

// maxTokens bounds the lines regions compares token by token.
const maxTokens = 1000

// regions is where a and b differ, by tokens: each run of tokens one has and the other not, as (a's text, b's text). A run only one side
// has takes the token before it (or after it, at the start) on both sides, so an insertion is named with where it goes.
func regions(a, b string) [][2]string {
	ta, tb := tokens(a), tokens(b)
	if len(ta) > maxTokens || len(tb) > maxTokens {
		return nil
	}
	common := commonOf(ta, tb)
	// kept marks the tokens of each side that the other shares, walking back from the ends.
	keptA, keptB := make([]bool, len(ta)), make([]bool, len(tb))
	for i, j := len(ta), len(tb); i > 0 && j > 0; {
		switch {
		case ta[i-1] == tb[j-1]:
			keptA[i-1], keptB[j-1] = true, true
			i, j = i-1, j-1
		case common[i-1][j] >= common[i][j-1]:
			i--
		default:
			j--
		}
	}
	var out [][2]string
	for i, j := 0, 0; i < len(ta) || j < len(tb); {
		if i < len(ta) && j < len(tb) && keptA[i] && keptB[j] {
			i, j = i+1, j+1
			continue
		}
		si, sj := i, j
		for i < len(ta) && !keptA[i] {
			i++
		}
		for j < len(tb) && !keptB[j] {
			j++
		}
		from, to := strings.Join(ta[si:i], ""), strings.Join(tb[sj:j], "")
		switch {
		case from != "" && to != "":
		case si > 0:
			from, to = ta[si-1]+from, tb[sj-1]+to
		case i < len(ta):
			from, to = from+ta[i], to+tb[j]
		}
		out = append(out, [2]string{from, to})
	}
	return out
}

// undigit is s with each run of digits as one 0.
func undigit(s string) string {
	var b strings.Builder
	prev := false
	for _, r := range s {
		d := unicode.IsDigit(r)
		if !d || !prev {
			if d {
				b.WriteByte('0')
			} else {
				b.WriteRune(r)
			}
		}
		prev = d
	}
	return b.String()
}
