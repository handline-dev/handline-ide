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
		out = append(out, line+lineState(l))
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

// answerArg is one --answer: `3=test:<name>` or `3=picture:<file>`.
var answerArg = regexp.MustCompile(`(?s)^([0-9]+)=(test|picture):(.+)$`)

// answerArgs are the --answer values as a finish's answers, a picture's file as an absolute path.
func answerArgs(p parsed) ([]any, bool) {
	var out []any
	for _, v := range p.each["--answer"] {
		m := answerArg.FindStringSubmatch(v)
		n, err := 0, error(nil)
		if m != nil {
			n, err = strconv.Atoi(m[1])
		}
		if m == nil || err != nil || n < 1 || strings.TrimSpace(m[3]) == "" {
			argProblem = fmt.Sprintf("--answer is N=test:<name> or N=picture:<file>; %q is not one", v)
			return nil, false
		}
		value := strings.TrimSpace(m[3])
		if m[2] == "picture" {
			value = absPaths([]string{value})[0]
		}
		out = append(out, map[string]any{"n": n, m[2]: value})
	}
	return out, true
}

// lineState is how a done line stands, after its row: "   answered by T5: test TestX in <file>", "   [open]", or "" when not started.
func lineState(l obj) string {
	a, _ := l["answer"].(map[string]any)
	switch {
	case str(l, "state") == "open":
		return "   [open: its sub-tasks are done and none answered it]"
	case a == nil:
		return ""
	case str(a, "kind") == "test":
		return fmt.Sprintf("   answered by T%d: test %s in %s", num(a, "task"), str(a, "name"), str(a, "file"))
	}
	return fmt.Sprintf("   answered by T%d: picture %s", num(a, "task"), str(a, "name"))
}

// answerLines are the lines a sub-task's newest finish answered, each with what shows it; none when it answered none.
func answerLines(t obj) []string {
	as := list(t, "answers")
	if len(as) == 0 {
		return nil
	}
	out := []string{"", "answers"}
	for _, a := range as {
		what := "picture " + str(a, "name")
		if str(a, "kind") == "test" {
			what = fmt.Sprintf("test %s in %s at %.12s", str(a, "name"), str(a, "file"), str(a, "sha"))
		}
		out = append(out, fmt.Sprintf("  line %d: %s", num(a, "n"), what))
	}
	return out
}
