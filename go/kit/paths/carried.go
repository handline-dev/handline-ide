package paths

import (
	"os"
	"path/filepath"
)

// UseCarriedTools puts the folder this program runs from last on PATH when it holds a tmux (the installed app carries one), so a tmux already
// on PATH comes first and a Mac with none still has one.
func UseCarriedTools() {
	if exe, err := os.Executable(); err == nil {
		os.Setenv("PATH", carriedPath(exe, os.Getenv("PATH")))
	}
}

func carriedPath(exe, path string) string {
	dir := filepath.Dir(exe)
	if fi, err := os.Stat(filepath.Join(dir, "tmux")); err != nil || fi.IsDir() {
		return path
	}
	for _, d := range filepath.SplitList(path) {
		if d == dir {
			return path
		}
	}
	if path == "" {
		return dir
	}
	return path + string(os.PathListSeparator) + dir
}

// ToolsBin is the folder tools.install puts a downloaded tool in (the GitHub tool), under the handline home, so no admin password is asked.
func ToolsBin(home string) string { return filepath.Join(home, "tools", "bin") }

// UseHomeTools puts ToolsBin last on PATH, so a tool already on PATH comes first and one installed later is found without a restart.
func UseHomeTools(home string) {
	dir := ToolsBin(home)
	path := os.Getenv("PATH")
	for _, d := range filepath.SplitList(path) {
		if d == dir {
			return
		}
	}
	if path != "" {
		dir = path + string(os.PathListSeparator) + dir
	}
	os.Setenv("PATH", dir)
}
