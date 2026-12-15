package taskwrites

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
)

// testLang is the language a test file's tests are found in by its name, "" for one whose tests are not read.
func testLang(p string) string {
	switch path.Ext(p) {
	case ".go":
		return "go"
	case ".py":
		return "py"
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return "ts"
	}
	return ""
}

// isTestFile is whether p is a test file: db.TestPath, or a Python test_*.py; a fixture under testdata is not.
func isTestFile(p string) bool {
	if slices.Contains(strings.Split(path.Dir(p), "/"), "testdata") {
		return false
	}
	return db.TestPath(p) || testLang(p) == "py" && strings.HasPrefix(path.Base(p), "test_")
}

// testDef matches the line that opens test name: Go `func <name>(`, Python `def <name>(`, a TS `it(` or `test(` titled name (its title
// may be on the next line).
func testDef(lang, name string) *regexp.Regexp {
	q := regexp.QuoteMeta(name)
	switch lang {
	case "go":
		return regexp.MustCompile(`^\s*func\s+` + q + `\s*[(\[]`)
	case "py":
		return regexp.MustCompile(`^\s*(async\s+)?def\s+` + q + `\s*\(`)
	}
	return regexp.MustCompile(`(^|[^\w.])(it|test)(\.\w+)*\(\s*(` + "`" + q + "`|'" + q + `'|"` + q + `")`)
}

// tsCall opens another test or group in a TS file, which ends a body opened before it.
var tsCall = regexp.MustCompile(`^\s*(it|test|describe)(\.\w+)*\(`)

// testBodies are the line ranges, from 1, of each test name in src: from the line that opens it to the line that closes it. Go's and TS's
// is the first later line at its depth or shallower that opens with } or ) (a TS test or group opened there ends it before); Python's
// is the line before the next statement at its depth or shallower. A signature that closes on a line of its own (`) {`, `):`) and a
// shallower comment or string inside the body do not end it.
func testBodies(src, lang, name string) [][2]int {
	def := testDef(lang, name)
	lines := strings.Split(src, "\n")
	var out [][2]int
	for i, l := range lines {
		head := l
		if lang == "ts" && i+1 < len(lines) && strings.HasSuffix(strings.TrimSpace(l), "(") { // a title wrapped to the next line
			head += " " + strings.TrimSpace(lines[i+1])
		}
		if !def.MatchString(head) {
			continue
		}
		out = append(out, [2]int{i + 1, bodyEnd(lines, i, lang)})
	}
	return out
}

// bodyEnd is the last line, from 1, of the body opened on lines[i].
func bodyEnd(lines []string, i int, lang string) int {
	depth := indent(lines[i])
	for j := i + 1; j < len(lines); j++ {
		t := strings.TrimSpace(lines[j])
		if t == "" || indent(lines[j]) > depth {
			continue
		}
		closes := t[0] == '}' || t[0] == ')'
		switch {
		case closes && (strings.HasSuffix(t, "{") || strings.HasSuffix(t, ":")): // a signature's own closing line
		case lang == "py" && !closes && t[0] != '#':
			return j
		case lang == "ts" && tsCall.MatchString(lines[j]):
			return j
		case closes && lang != "py":
			return j + 1
		}
	}
	return len(lines)
}

func indent(l string) int {
	return len(l) - len(strings.TrimLeft(l, " \t"))
}

var hunkHead = regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)(?:,(\d+))? @@`)

// touched is a span of new-side lines a change touches: the lines it adds, or for a hunk that only removes (cut), the two lines either
// side of the cut.
type touched struct {
	lo, hi int
	cut    bool
}

// touchedLines are the spans a `git diff -U0` touches.
func touchedLines(diff string) []touched {
	var out []touched
	for _, l := range strings.Split(diff, "\n") {
		m := hunkHead.FindStringSubmatch(l)
		if m == nil {
			continue
		}
		start, _ := strconv.Atoi(m[1])
		count := 1
		if m[2] != "" {
			count, _ = strconv.Atoi(m[2])
		}
		if count == 0 {
			out = append(out, touched{start, start + 1, true})
			continue
		}
		out = append(out, touched{start, start + count - 1, false})
	}
	return out
}

// inBody is whether a span changes one of bodies: added lines inside it, or a cut with both its sides inside it.
func inBody(bodies [][2]int, spans []touched) bool {
	for _, b := range bodies {
		for _, s := range spans {
			if s.cut && b[0] <= s.lo && s.hi <= b[1] || !s.cut && s.lo <= b[1] && b[0] <= s.hi {
				return true
			}
		}
	}
	return false
}

// renamedFrom is the path the file at p, added by base..tip, was moved from, "" when it is new.
func renamedFrom(repo, base, tip, p string) string {
	r := gitrun.RunTimeout(repo, 30*time.Second, "--no-optional-locks", "diff", "-M", "--name-status", "-z", base, tip)
	f := strings.Split(r.Stdout, "\x00")
	for i := 0; i+2 < len(f); i++ {
		if strings.HasPrefix(f[i], "R") && f[i+2] == p {
			return f[i+1]
		}
	}
	return ""
}

// namesTest is whether src has name as words of their own: how a test is found in a language whose tests are not read.
func namesTest(src, name string) bool {
	return regexp.MustCompile(`(^|\W)` + regexp.QuoteMeta(name) + `(\W|$)`).MatchString(src)
}

// proseOrData are the files that may name a test and never hold one, in a language whose tests are not read.
var proseOrData = []string{".md", ".txt", ".rst", ".json", ".yaml", ".yml", ".toml", ".xml", ".lock", ".cfg", ".ini", ".html", ".css", ".csv", ".log"}

// mayHoldTest is whether the file at p may hold a test: a test file in a language read here, any source file outside testdata in another.
func mayHoldTest(p string) bool {
	if testLang(p) != "" {
		return isTestFile(p)
	}
	return !slices.Contains(proseOrData, strings.ToLower(path.Ext(p))) && !slices.Contains(strings.Split(path.Dir(p), "/"), "testdata")
}

// changedTest is the test file of ch that holds test name, added by ch or with its body changed by it; "" and why when none does. In a
// language whose tests are not read (testLang), a changed file that names it is taken: a test may stand beside the code it tests there.
func changedTest(repo string, ch gitrun.Change, name string) (file, why string) {
	unchanged, unread := "", ""
	for _, f := range ch.Files {
		lang := testLang(f.Path)
		if f.Status == 'D' || f.Binary || !mayHoldTest(f.Path) {
			continue
		}
		src := gitrun.Run(repo, "show", ch.Tip+":"+f.Path)
		if src.RC != 0 && lang == "" { // a submodule, say: no file to read a test in
			continue
		}
		if src.RC != 0 {
			return "", fmt.Sprintf("%s at %s could not be read: %s", f.Path, shortID(ch.Tip), strings.TrimSpace(src.Stderr))
		}
		if lang == "" {
			if unread == "" && namesTest(src.Stdout, name) {
				unread = f.Path
			}
			continue
		}
		bodies := testBodies(src.Stdout, lang, name)
		if len(bodies) == 0 {
			continue
		}
		from := []string{ch.Base, ch.Tip, "--", f.Path}
		if f.Status == 'A' {
			was := renamedFrom(repo, ch.Base, ch.Tip, f.Path)
			if was == "" {
				return f.Path, ""
			}
			from = []string{ch.Base + ":" + was, ch.Tip + ":" + f.Path} // a moved file: what changed in the move
		}
		d := gitrun.RunTimeout(repo, 30*time.Second, append([]string{"--no-optional-locks", "diff", "-U0", "--no-color", "--no-ext-diff"}, from...)...)
		if d.RC != 0 {
			return "", fmt.Sprintf("the change to %s could not be read: %s", f.Path, strings.TrimSpace(d.Stderr))
		}
		if inBody(bodies, touchedLines(d.Stdout)) {
			return f.Path, ""
		}
		unchanged = f.Path
	}
	if unread != "" && unchanged == "" {
		return unread, ""
	}
	if unchanged != "" {
		return "", fmt.Sprintf("test %s in %s is not changed by the change at %s: only a test it adds or whose body it changes answers a line", name, unchanged, shortID(ch.Tip))
	}
	return "", fmt.Sprintf("no test %s in a file of the change at %s", name, shortID(ch.Tip))
}
