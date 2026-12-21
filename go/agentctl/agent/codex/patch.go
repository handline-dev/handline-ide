package codex

import (
	"path/filepath"
	"strings"
)

// PatchPaths returns the paths named by apply_patch, resolving relative paths against the hook's working directory.
func PatchPaths(input map[string]any, cwd string) []string {
	command, _ := input["command"].(string)
	start, body, _ := strings.Cut(strings.TrimSpace(command), "\n")
	if strings.TrimSuffix(start, "\r") != "*** Begin Patch" {
		return nil
	}
	var paths []string
	for line := range strings.SplitSeq(body, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if line == "*** End Patch" {
			break
		}
		for _, prefix := range []string{"*** Add File: ", "*** Update File: ", "*** Delete File: ", "*** Move to: "} {
			name, ok := strings.CutPrefix(line, prefix)
			if !ok {
				continue
			}
			name = strings.TrimSpace(name)
			if name == "" {
				break
			}
			if !filepath.IsAbs(name) {
				name = filepath.Join(cwd, name)
			}
			paths = append(paths, name)
			break
		}
	}
	return paths
}
