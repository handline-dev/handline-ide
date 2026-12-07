package main

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// numberedLine is `--line 3="<text>"`: line 3 changed, or dropped with nothing after the =.
var numberedLine = regexp.MustCompile(`(?s)^([0-9]+)=(.*)$`)

// lineArgs are the --line values as task.new's and task.edit's lines: `<text>` adds the next number, `3=<text>` changes 3, `3=` drops it.
func lineArgs(p parsed) ([]any, bool) {
	var out []any
	for _, v := range p.each["--line"] {
		m := numberedLine.FindStringSubmatch(v)
		if m == nil {
			if strings.TrimSpace(v) == "" {
				argProblem = `--line needs the line's text: --line "<text>"`
				return nil, false
			}
			out = append(out, map[string]any{"text": v})
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 {
			argProblem = fmt.Sprintf("%q is not a line number", m[1])
			return nil, false
		}
		out = append(out, map[string]any{"n": n, "text": m[2]})
	}
	return out, true
}

// newLineArgs are lineArgs for a new task, which takes only `<text>`: its lines are numbered in order.
func newLineArgs(p parsed) ([]any, bool) {
	lines, ok := lineArgs(p)
	for _, l := range lines {
		if _, numbered := l.(map[string]any)["n"]; numbered {
			argProblem = `a new task's lines are numbered in order: --line "<text>" for each`
			return nil, false
		}
	}
	return lines, ok
}

// coversArg is --covers as covers: `1,3` (T-less numbers, commas or spaces), or `none` for an empty list.
func coversArg(p parsed) ([]any, bool, bool) {
	v, given := p.opt("--covers")
	if !given {
		return nil, false, true
	}
	out := []any{}
	if strings.TrimSpace(v) == "none" {
		return out, true, true
	}
	for _, f := range strings.FieldsFunc(v, func(r rune) bool { return r == ',' || r == ' ' }) {
		n, err := strconv.Atoi(f)
		if err != nil || n < 1 {
			argProblem = fmt.Sprintf("--covers is line numbers such as 1,3, or none; %q is not one", f)
			return nil, false, false
		}
		out = append(out, n)
	}
	if len(out) == 0 {
		argProblem = "--covers is line numbers such as 1,3, or none"
		return nil, false, false
	}
	return out, true, true
}

// doneLines are a task's done lines, each with the sub-tasks that cover it and one no sub-task covers marked; none for a task without.
func doneLines(t obj) []string {
	lines := list(t, "lines")
	if len(lines) == 0 {
		return nil
	}
	out := []string{"", "done lines"}
	for _, l := range lines {
		line := fmt.Sprintf("  %d. %s", num(l, "n"), str(l, "text"))
		by, _ := l["covered_by"].([]any)
		if len(by) == 0 {
			line += "   [no sub-task covers it]"
		} else {
			refs := make([]string, len(by))
			for i, k := range by {
				refs[i] = fmt.Sprintf("T%v", k)
			}
			line += "   covered by " + strings.Join(refs, ", ")
		}
		out = append(out, line)
	}
	return out
}

// coversNote is a child task row's covers: "   covers 1, 3", the mark "   [covers no line]", or "" when its parent has no lines.
func coversNote(k obj) string {
	ns, given := k["covers"].([]any)
	switch {
	case !given:
		return ""
	case k["covers_none"] == true:
		return "   [covers no line]"
	case len(ns) == 0:
		return ""
	}
	s := make([]string, len(ns))
	for i, n := range ns {
		s[i] = fmt.Sprint(n)
	}
	return "   covers " + strings.Join(s, ", ")
}
