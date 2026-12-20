package session

import (
	"path"
	"slices"
	"strings"
)

// learnedPrefix marks one of HeavyRun's commands as a command the workspace learned is heavy, by its CommandKey.
const learnedPrefix = "@cost:"

// Learned is HeavyRun's command for a command key learned heavy.
func Learned(key string) string { return learnedPrefix + key }

// interpreters are the programs whose command is the script they run, by name with any version dropped (python3.12 is python).
var interpreters = map[string]bool{"python": true, "node": true, "ruby": true, "perl": true, "php": true, "bun": true, "deno": true,
	"tsx": true, "ts-node": true, "sh": true, "bash": true, "zsh": true}

// CommandKey is what names a command whatever its arguments: the script an interpreter runs (gen.py for python3 tools/gen.py --n 4,
// the module for python -m), else the program (ffmpeg); "" for an interpreter given inline code or nothing. uv run and poetry run are
// read through. The base names are kept, so the key is the same as an agent types it and as the process table shows it.
func CommandKey(words []string) string {
	if len(words) == 0 {
		return ""
	}
	prog := path.Base(strings.TrimPrefix(words[0], "-")) // a login shell is -zsh
	name := strings.TrimRight(strings.ToLower(prog), "0123456789.")
	rest := words[1:]
	if (name == "uv" || name == "poetry") && len(rest) > 1 && rest[0] == "run" {
		return CommandKey(afterFlags(rest[1:], runValueFlags))
	}
	if !interpreters[name] {
		return prog
	}
	for i := 0; i < len(rest); i++ {
		switch a := rest[i]; {
		case a == "-m" && i+1 < len(rest):
			return rest[i+1]
		case a == "-c" || a == "-e" || a == "--eval" || a == "-":
			return ""
		case interpreterValueFlags[a]:
			i++
		case !strings.HasPrefix(a, "-"):
			return path.Base(a)
		}
	}
	return ""
}

// interpreterValueFlags are an interpreter's flags that take the next word (python -W ignore, node -r ts-node/register).
var interpreterValueFlags = map[string]bool{"-W": true, "-X": true, "-r": true, "--require": true, "--import": true, "--loader": true,
	"-I": true}

// runValueFlags are uv run's and poetry run's flags that take the next word.
var runValueFlags = map[string]bool{"--with": true, "--python": true, "-p": true, "--from": true, "--project": true, "--directory": true,
	"--env-file": true, "-C": true}

// afterFlags is words from the first that is neither a flag nor the value of one in takesValue.
func afterFlags(words []string, takesValue map[string]bool) []string {
	for i := 0; i < len(words); i++ {
		switch w := words[i]; {
		case takesValue[w]:
			i++
		case !strings.HasPrefix(w, "-"):
			return words[i:]
		}
	}
	return nil
}

// bashCall is whether a command line is the shell an agent's Bash call runs its command in (sh, bash or zsh -c): a command whose
// parent it is was typed by the agent, not run by a script.
func bashCall(words []string) bool {
	if len(words) < 2 {
		return false
	}
	switch path.Base(strings.TrimPrefix(words[0], "-")) {
	case "sh", "bash", "zsh":
	default:
		return false
	}
	return slices.ContainsFunc(words[1:], func(w string) bool {
		return w == "-c" || strings.HasPrefix(w, "-") && strings.HasSuffix(w, "c") && !strings.HasPrefix(w, "--")
	})
}

// underHlUse is whether a command line is hl use running a command here: a run hl use heavy kept here counts as a run of it.
func underHlUse(words []string) bool {
	return len(words) > 1 && path.Base(words[0]) == "hl" && words[1] == "use"
}

// What makes a run of a command heavy: fixed, no settings. A run under HeavyDensity cores on average (a server left running, a watch)
// is not heavy however long it ran.
const (
	HeavyCPUSecs = 120 // two core-minutes
	HeavyDensity = 0.5 // cores, on average over its wall time
)

// unlearned are commands never learned heavy: hl, whose run elsewhere costs here nothing, and the agent CLIs; the tools of many
// subcommands (one heavy go test would steer every go vet) and the wrappers whose cost is another command's; and names any package's
// entry point has.
var unlearned = []string{"hl", "claude", "codex", "opencode",
	"go", "cargo", "git", "make", "pnpm", "npm", "npx", "yarn", "gradle", "gradlew", "mvn", "mvnw", "xcodebuild", "xcrun", "swift",
	"bazel", "docker", "timeout", "env", "time", "xargs", "nice", "caffeinate", "sudo", "watch",
	"cli.js", "index.js", "main.js", "cli.mjs", "index.mjs"}

// CostOf reads a process of an agent that ended, from its command line and its parent's, its CPU seconds with its reaped children's,
// and its wall seconds: the command it was (CommandKey) and whether its run was heavy. ok is false for a process that was not a
// command the agent typed in a Bash call or ran through hl use here, or one never learned.
func CostOf(cmd, parent string, cpuSecs float64, wallS int64) (key string, heavy, ok bool) {
	words, up := strings.Fields(cmd), strings.Fields(parent)
	if !bashCall(up) && !underHlUse(up) {
		return "", false, false
	}
	if key = CommandKey(words); key == "" || slices.Contains(unlearned, key) {
		return "", false, false
	}
	heavy = cpuSecs >= HeavyCPUSecs && wallS > 0 && cpuSecs/float64(wallS) >= HeavyDensity
	return key, heavy, true
}
