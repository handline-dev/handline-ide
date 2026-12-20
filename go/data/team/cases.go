package team

import (
	"embed"
	"io/fs"
	"path"
	"slices"
	"strings"
)

// casesDir holds the team cases shipped with Handline: one Markdown file each, its name the case's name (README.md is not a case).
//
//go:embed cases
var casesDir embed.FS

// casesFS is where Cases reads; a test points it at its own fixtures (UseCases).
var casesFS fs.FS = mustSub(casesDir, "cases")

// UseCases has Cases read f instead of the shipped cases, for a test, until the returned func puts them back.
func UseCases(f fs.FS) (restore func()) {
	was := casesFS
	casesFS = f
	return func() { casesFS = was }
}

func mustSub(f fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err)
	}
	return sub
}

// Case is one team case: Name is its file's name without .md, Title its `# ` line, Line the first paragraph after it, Text the whole file.
type Case struct {
	Name, Title, Line, Text string
}

// Cases are the shipped team cases, by name.
func Cases() []Case {
	names, _ := fs.Glob(casesFS, "*.md")
	out := make([]Case, 0, len(names))
	for _, n := range names {
		if n == "README.md" {
			continue
		}
		b, err := fs.ReadFile(casesFS, n)
		if err != nil {
			continue
		}
		out = append(out, parseCase(strings.TrimSuffix(path.Base(n), ".md"), string(b)))
	}
	slices.SortFunc(out, func(a, b Case) int { return strings.Compare(a.Name, b.Name) })
	return out
}

// CaseNamed is the case of that name; ok false for none.
func CaseNamed(name string) (Case, bool) {
	for _, c := range Cases() {
		if c.Name == name {
			return c, true
		}
	}
	return Case{}, false
}

func parseCase(name, text string) Case {
	c := Case{Name: name, Title: name, Text: strings.TrimSpace(text)}
	lines := strings.Split(c.Text, "\n")
	i := 0
	if len(lines) > 0 && strings.HasPrefix(lines[0], "# ") {
		c.Title = strings.TrimSpace(lines[0][2:])
		i = 1
	}
	for ; i < len(lines); i++ {
		if l := strings.TrimSpace(lines[i]); l != "" {
			if !strings.HasPrefix(l, "#") {
				c.Line = l
			}
			break
		}
	}
	return c
}
