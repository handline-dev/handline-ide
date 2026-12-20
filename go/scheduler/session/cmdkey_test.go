package session

import (
	"strings"
	"testing"
)

func TestCommandKeyNamesTheScriptElseTheProgram(t *testing.T) {
	for line, want := range map[string]string{
		"python3 tools/gen.py --n 4":                      "gen.py",
		"/opt/homebrew/bin/python3.12 -u /w/tools/gen.py": "gen.py",
		"Python /w/tools/gen.py":                          "gen.py",
		"python -m diffusers.cli --steps 30":              "diffusers.cli",
		"uv run python tools/gen.py":                      "gen.py",
		"node scripts/pixel.mjs a.png":                    "pixel.mjs",
		"/bin/bash ./tools/render.sh":                     "render.sh",
		"./tools/render.sh 4":                             "render.sh",
		"/opt/homebrew/bin/ffmpeg -i a.mov b.mp4":         "ffmpeg",
		"python3 -c print(1)":                             "",
		"zsh -c ls":                                       "",
		"python3":                                         "",
	} {
		if got := CommandKey(strings.Fields(line)); got != want {
			t.Errorf("%s: %q, want %q", line, got, want)
		}
	}
}

// A command an agent typed (its parent the Bash call's shell -c, or hl use running it here) is heavy past two core-minutes at half a
// core or more; a server that idled to it is not, nor is a command a script ran, nor a tool of many subcommands, a wrapper, hl or
// an agent CLI.
func TestCostOfLearnsOnlyATypedHeavyCommand(t *testing.T) {
	zsh := "/bin/zsh -c -l source x && eval python3 gen.py"
	for _, c := range []struct {
		cmd, parent string
		secs        float64
		wall        int64
		key         string
		heavy, ok   bool
	}{
		{"python3 gen.py", zsh, HeavyCPUSecs, 200, "gen.py", true, true},
		{"python3 gen.py", zsh, HeavyCPUSecs - 1, 200, "gen.py", false, true},
		{"python3 gen.py", zsh, 600, 3600, "gen.py", false, true}, // a sixth of a core: a server
		{"ffmpeg -i a.mov b.mp4", "bash -lc ffmpeg", 300, 60, "ffmpeg", true, true},
		{"python3 gen.py", "hl use heavy -- python3 gen.py", 300, 60, "gen.py", true, true},
		{"python3 gen.py", "/bin/bash tools/render.sh", 600, 60, "", false, false}, // a script's
		{"python3 gen.py", "node /x/claude/cli.js", 600, 60, "", false, false},
		{"go test ./...", zsh, 6000, 600, "", false, false},
		{"timeout 600 python3 gen.py", zsh, 600, 60, "", false, false},
		{"hl use heavy -- python3 gen.py", zsh, 600, 60, "", false, false},
		{"node /x/claude-code/cli.js", zsh, 600, 60, "", false, false},
	} {
		key, heavy, ok := CostOf(c.cmd, c.parent, c.secs, c.wall)
		if key != c.key || heavy != c.heavy || ok != c.ok {
			t.Errorf("%s under %s, %vs in %ds: %q %v %v", c.cmd, c.parent, c.secs, c.wall, key, heavy, ok)
		}
	}
}

// A command learned heavy is steered whatever its arguments, as the program or script it is; another script, a version ask, and the
// same command through hl use are not.
func TestRunGuardSteersALearnedCommand(t *testing.T) {
	no := func(string) bool { return false }
	heavy := HeavyRun
	heavy.Cmds = append(append([]string{}, heavy.Cmds...), Learned("gen.py"), Learned("ffmpeg"))
	guard := func(cmd string) string { return RunGuard("Bash", map[string]any{"command": cmd}, []Run{heavy}, no) }
	want := "Refused: python3 tools/gen.py --n 4 is a heavy run (its last run here took over two core-minutes), which the sharing " +
		"policy may send to a lent Mac; nothing ran. Run hl use heavy -- python3 tools/gen.py --n 4."
	if got := guard("cd /w && python3 tools/gen.py --n 4"); got != want {
		t.Fatalf("refusal:\n got %s\nwant %s", got, want)
	}
	if got := guard("ffmpeg -i a.mov b.mp4"); got == "" {
		t.Fatal("ffmpeg let through")
	}
	for _, cmd := range []string{"python3 tools/other.py", "ffmpeg -version", "hl use heavy -- python3 tools/gen.py", "python3 -c 'gen.py'"} {
		if got := guard(cmd); got != "" {
			t.Errorf("%s refused: %s", cmd, got)
		}
	}
}
