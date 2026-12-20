package session

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"mvdan.cc/sh/v3/syntax"

	"github.com/handline/handline/go/scheduler/leases"
)

// transparent are the words that run the command after them as it is.
var transparent = map[string]bool{"exec": true, "time": true, "nice": true, "env": true, "command": true, "sudo": true, "caffeinate": true,
	"timeout": true}

var shells = map[string]bool{"bash": true, "sh": true, "zsh": true}

// preset is the preset (runs.Presets) a command is one of: "@build-test", "@simulator" or "@browser", "" when none. words is one
// command, its leading assignments and transparent words already dropped.
func preset(words []string) string {
	name := path.Base(words[0])
	rest := words[1:]
	switch {
	case name == "xcrun":
		if len(rest) >= 2 && rest[0] == "simctl" && rest[1] == "boot" {
			return "@simulator"
		}
	case name == "open":
		for i, r := range rest {
			if r == "-a" && i+1 < len(rest) && strings.HasPrefix(path.Base(strings.TrimSuffix(rest[i+1], "/")), "Simulator") {
				return "@simulator"
			}
		}
	case name == "xcodebuild":
		if has(rest, "test") || has(rest, "test-without-building") {
			for i, r := range rest {
				if r == "-destination" && i+1 < len(rest) && strings.Contains(rest[i+1], "Simulator") {
					return "@simulator"
				}
			}
		}
	case name == "emulator":
		for _, r := range rest {
			if r == "-avd" || strings.HasPrefix(r, "@") {
				return "@simulator"
			}
		}
	case name == "playwright":
		return playwright(rest)
	case name == "hl":
		if len(rest) >= 2 && rest[0] == "sim" && rest[1] == "boot" {
			return "@simulator"
		}
		if len(rest) > 1 && rest[0] == "browser" && rest[1] != "close" {
			return "@browser"
		}
	case runners[name]:
		if i := firstArg(name, rest); i >= 0 && path.Base(rest[i]) == "playwright" {
			return playwright(rest[i+1:])
		}
	case strings.Contains(strings.ToLower(name), "chrom"):
		for _, r := range rest {
			if strings.HasPrefix(r, "--headless") {
				return "@browser"
			}
		}
	}
	if heavy(name, rest) {
		return "@build-test"
	}
	return ""
}

func has(words []string, w string) bool {
	for _, x := range words {
		if x == w {
			return true
		}
	}
	return false
}

// runners are the package runners whose first argument is a script or a program.
var runners = map[string]bool{"npx": true, "pnpx": true, "bunx": true, "pnpm": true, "npm": true, "yarn": true, "bun": true}

// heavyVerbs are the subcommands that make a tool's run a test or build run, by the tool's name.
var heavyVerbs = map[string]map[string]bool{
	"go":     {"test": true, "build": true},
	"cargo":  {"test": true, "build": true, "bench": true, "nextest": true},
	"swift":  {"test": true, "build": true},
	"bazel":  {"test": true, "build": true},
	"gradle": {"test": true, "build": true, "check": true},
	"mvn":    {"test": true, "package": true, "install": true, "verify": true},
	"xcodebuild": {"build": true, "test": true, "test-without-building": true, "build-for-testing": true, "archive": true,
		"analyze": true},
}

// valueFlags are the flags before a tool's verb that take the next word as their value.
var valueFlags = map[string]map[string]bool{
	"go":     {"-C": true},
	"gradle": {"-p": true, "-b": true, "-c": true, "--project-dir": true, "-x": true, "--exclude-task": true},
	"mvn":    {"-f": true, "-pl": true, "-rf": true},
	"cargo":  {"--color": true, "-Z": true, "--config": true, "-C": true},
	"xcodebuild": {"-scheme": true, "-project": true, "-workspace": true, "-target": true, "-configuration": true, "-sdk": true,
		"-destination": true, "-derivedDataPath": true, "-resultBundlePath": true, "-arch": true, "-xcconfig": true, "-jobs": true,
		"-testPlan": true, "-toolchain": true, "-clonedSourcePackagesDirPath": true, "-only-testing": true, "-skip-testing": true},
}

// xcodebuildOptions are the flags of an xcodebuild build that take no value; with no action, any other flag (-list,
// -resolvePackageDependencies) is not a build.
var xcodebuildOptions = map[string]bool{"-quiet": true, "-allowProvisioningUpdates": true, "-parallelizeTargets": true,
	"-enableCodeCoverage": true, "-skipPackagePluginValidation": true, "-skipMacroValidation": true}

// heavy is whether a command is a test or build run. A command that only asks a tool its version or help is not.
func heavy(name string, rest []string) bool {
	if name == "gradlew" || name == "mvnw" { // the wrappers
		name = strings.TrimSuffix(name, "w")
	}
	for _, r := range rest {
		if r == "--version" || r == "-version" || r == "--help" || r == "-help" || r == "-h" || (r == "-V" && name != "mvn") { // mvn -V builds
			return false
		}
	}
	switch {
	case name == "pytest" || name == "vitest" || name == "jest":
		return true
	case (name == "uv" || name == "poetry") && len(rest) > 1 && rest[0] == "run":
		return heavy(path.Base(rest[1]), rest[2:])
	case strings.HasPrefix(name, "python"):
		for i := 0; i+1 < len(rest); i++ {
			if rest[i] == "-m" {
				return rest[i+1] == "pytest"
			}
		}
		return false
	case runners[name]:
		i := firstArg(name, rest)
		if i < 0 {
			return false
		}
		script := path.Base(rest[i])
		return script == "test" || script == "build" || script == "vitest" || script == "jest" || strings.HasPrefix(script, "test:") ||
			strings.HasPrefix(script, "build:")
	}
	verbs := operands(rest, valueFlags[name])
	switch name {
	case "gradle", "mvn":
		for _, v := range verbs {
			v = v[strings.LastIndex(v, ":")+1:] // gradle's :app:test
			if heavyVerbs[name][v] || strings.HasPrefix(v, "assemble") {
				return true
			}
		}
		return false
	case "xcodebuild":
		for _, v := range verbs {
			if heavyVerbs[name][v] {
				return true
			}
		}
		if len(verbs) > 0 {
			return false
		}
		for _, r := range rest { // no action is build, unless a flag asks for something else
			if strings.HasPrefix(r, "-") && !valueFlags[name][r] && !xcodebuildOptions[r] {
				return false
			}
		}
		return true
	}
	return len(verbs) > 0 && heavyVerbs[name][verbs[0]]
}

// operands are the words that are not flags, KEY=VALUE settings, nor the values of the flags in takesValue.
func operands(words []string, takesValue map[string]bool) []string {
	var out []string
	for i := 0; i < len(words); i++ {
		switch w := words[i]; {
		case takesValue[w]:
			i++
		case strings.HasPrefix(w, "-") || strings.HasPrefix(w, "+") || strings.Contains(w, "="): // a flag, +toolchain, KEY=VALUE
		default:
			out = append(out, w)
		}
	}
	return out
}

// playwright is "@browser" unless playwright's arguments only install, list or describe.
func playwright(args []string) string {
	if len(args) > 0 {
		switch args[0] {
		case "install", "install-deps", "uninstall", "--version", "-V", "--help", "-h", "help":
			return ""
		}
	}
	return "@browser"
}

// firstArg is the index of the program or script a package runner's arguments run, -1 for none: past the flags (and the values of
// those that take one), any exec, dlx or run, and yarn's workspace and its name, so in `pnpm add playwright` it is add.
func firstArg(runner string, args []string) int {
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case runner == "npm" && (a == "-w" || a == "--workspace"): // pnpm's -w takes no value
			i++
		case a == "--filter" || a == "-F" || a == "-C" || a == "--dir" || a == "-p" || a == "--package" || a == "--prefix" || a == "--cwd" ||
			a == "workspace":
			i++
		case strings.HasPrefix(a, "-") || a == "exec" || a == "dlx" || a == "run" || a == "x":
		default:
			return i
		}
	}
	return -1
}

// literal is a word's text when it is fixed before the shell runs (quotes removed), "" when it holds an expansion.
func literal(w *syntax.Word) string {
	var b strings.Builder
	for _, p := range w.Parts {
		switch p := p.(type) {
		case *syntax.Lit:
			b.WriteString(p.Value)
		case *syntax.SglQuoted:
			b.WriteString(p.Value)
		case *syntax.DblQuoted:
			for _, q := range p.Parts {
				l, ok := q.(*syntax.Lit)
				if !ok {
					return ""
				}
				b.WriteString(l.Value)
			}
		default:
			return ""
		}
	}
	return b.String()
}

// dropRunners is words without the leading transparent words, their flags and the values those take, env's NAME=VALUE words and
// timeout's duration.
func dropRunners(w []string) []string {
	for len(w) > 0 && (transparent[w[0]] || strings.HasPrefix(w[0], "-") || strings.Contains(w[0], "=")) {
		runner := w[0]
		w = w[1:]
		if runner == "-n" || runner == "-u" || runner == "-g" || runner == "-k" || runner == "-s" { // these take a value
			if len(w) > 0 {
				w = w[1:]
			}
			continue
		}
		if runner == "timeout" {
			for len(w) > 0 && strings.HasPrefix(w[0], "-") {
				if (w[0] == "-k" || w[0] == "-s") && len(w) > 1 {
					w = w[1:]
				}
				w = w[1:]
			}
			if len(w) > 0 {
				w = w[1:] // the duration
			}
		}
	}
	return w
}

// Commands are the commands in a shell script, each as its words without the leading transparent words (dropRunners), in order; none
// when the script cannot be parsed. It reads the script as shell, so words in quotes and heredoc bodies are not commands; bash -c and
// sh -c are read one level deep, after the shell's own command. A command run through hl use is one call of hl, so what it runs is
// not read.
func Commands(script string) [][]string {
	var out [][]string
	eachCommand(script, 0, literal, func(words []string, _ []*syntax.Redirect) { out = append(out, words) })
	return out
}

// eachCommand visits the commands Commands lists, each with its redirections; text is how a word is read.
func eachCommand(script string, depth int, text func(*syntax.Word) string, visit func(words []string, redirs []*syntax.Redirect)) {
	file, err := syntax.NewParser(syntax.Variant(syntax.LangBash)).Parse(strings.NewReader(script), "")
	if err != nil {
		return
	}
	syntax.Walk(file, func(n syntax.Node) bool {
		stmt, ok := n.(*syntax.Stmt)
		if !ok {
			return true
		}
		call, ok := stmt.Cmd.(*syntax.CallExpr)
		if !ok {
			return true
		}
		var w []string
		for _, a := range call.Args {
			w = append(w, text(a))
		}
		if w = dropRunners(w); len(w) == 0 || w[0] == "" {
			return true
		}
		visit(w, stmt.Redirs)
		if shells[path.Base(w[0])] && depth == 0 && preset(w) == "" {
			for i, a := range w[1:] {
				if a == "-c" && i+2 < len(w) {
					eachCommand(w[i+2], depth+1, text, visit)
					break
				}
			}
		}
		return true
	})
}

// Covers is whether a shared run's command cmd covers a command's words: a preset by what preset knows; else the program by name
// (xcodebuild covers /usr/bin/xcodebuild build) or by path (tools/check.sh covers bash -x ./tools/check.sh), with cmd's other words
// first after the program's flags (go test covers go -C go test ./x). A version, help or listing call (xcodebuild -version) is not.
func Covers(cmd string, words []string) bool {
	if key, ok := strings.CutPrefix(cmd, learnedPrefix); ok {
		return key != "" && CommandKey(words) == key && !slices.ContainsFunc(words[1:], func(a string) bool { return asks[a] })
	}
	if cmd == testsOnly {
		return preset(words) == "@build-test" && testRun(path.Base(words[0]), words[1:])
	}
	if strings.HasPrefix(cmd, "@") {
		return preset(words) == cmd
	}
	fields := strings.Fields(cmd)
	if len(fields) == 0 || len(words) == 0 {
		return false
	}
	prog, args := words[0], words[1:]
	if shells[path.Base(prog)] { // bash -x tools/check.sh
		for len(args) > 0 && strings.HasPrefix(args[0], "-") && args[0] != "-c" {
			args = args[1:]
		}
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			prog, args = args[0], args[1:]
		}
	}
	if slices.ContainsFunc(args, func(a string) bool { return asks[a] }) {
		return false
	}
	if strings.Contains(fields[0], "/") {
		want, got := path.Clean(fields[0]), path.Clean(prog)
		if got != want && (strings.HasPrefix(want, "/") || !strings.HasSuffix(got, "/"+want)) {
			return false
		}
	} else if path.Base(prog) != fields[0] {
		return false
	}
	ops := operands(args, valueFlags[fields[0]])
	return len(ops) >= len(fields)-1 && slices.Equal(ops[:len(fields)-1], fields[1:])
}

// asks are the flags of a call that only asks for a version, help or a listing.
var asks = map[string]bool{"--version": true, "-version": true, "--help": true, "-help": true, "-h": true, "-list": true,
	"-showsdks": true, "-showBuildSettings": true, "-showdestinations": true}

// Run is a shared run as the guard reads it (run.list).
type Run struct {
	Kind   string // its lease kind, scope:name
	Name   string
	Cmds   []string
	AtOnce int
	SetBy  string
	Why    string
}

// RunGuard is the reason to refuse a Bash call with a command one of runs covers while the agent holds no turn at it (holds, by lease
// kind), "" to let it through. With no runs nothing is refused.
func RunGuard(tool string, toolInput any, runs []Run, holds func(kind string) bool) string {
	in, _ := toolInput.(map[string]any)
	command, ok := in["command"].(string)
	if tool != "Bash" || !ok || len(runs) == 0 {
		return ""
	}
	for _, w := range Commands(command) {
		var by []Run
		held := false // a turn at a shared run that covers it: it runs here, under that turn
		for _, r := range runs {
			if !slices.ContainsFunc(r.Cmds, func(c string) bool { return Covers(c, w) }) {
				continue
			}
			if r.Kind != leases.Heavy && holds(r.Kind) {
				held = true
			} else {
				by = append(by, r)
			}
		}
		if held {
			by = slices.DeleteFunc(by, func(r Run) bool { return r.Kind == leases.Heavy })
		}
		if len(by) > 0 {
			return runRefusal(w, by)
		}
	}
	return ""
}

// HeavyRun is the run the guard adds while the sharing policy steers heavy runs (run.list share_heavy): a test run, which hl use heavy
// places. An agent holding a turn at a shared run that covers the command runs it under that turn instead.
var HeavyRun = Run{Kind: leases.Heavy, Name: leases.Heavy, Cmds: []string{testsOnly}}

func runRefusal(words []string, by []Run) string {
	var names, shared []string
	var one Run
	for _, r := range by {
		names = append(names, r.Name)
		if r.Kind != leases.Heavy {
			shared, one = append(shared, r.Name), r
		}
	}
	use := "hl use " + strings.Join(names, " ")
	cmd := strings.Join(words, " ")
	how := use + " -- " + cmd
	if name := path.Base(words[0]); name == "xcrun" || name == "open" { // they return at once and leave the simulator running
		how = use + " --hold, then " + cmd + ", then hl use --release"
	}
	var what string
	switch {
	case len(shared) == 0:
		what := "a test run"
		if !Covers(testsOnly, words) {
			what = "a heavy run (its last run here took over two core-minutes)"
		}
		return "Refused: " + cmd + " is " + what + ", which the sharing policy may send to a lent Mac; nothing ran. Run " + how + "."
	case len(shared) == 1:
		what = fmt.Sprintf("the shared run %s covers (at most %d at once, set by %s: %s)", one.Name, one.AtOnce, one.SetBy, one.Why)
	default:
		what = "the shared runs " + strings.Join(shared, " and ") + " cover"
	}
	return "Refused: " + cmd + " is a command " + what + ", run outside hl use; nothing ran. Run " + how + "."
}
