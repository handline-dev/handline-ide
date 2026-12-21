package gitrun

import (
	"path"
	"strings"
)

// SecretExcludes are the basename patterns used for private files in projects and lent snapshots.
var SecretExcludes = []string{
	".env", ".env.*", "!.env.example", "*.pem", "*.p12", "id_rsa*", "id_ed25519*", ".DS_Store",
	"*.p8", "*.key", "*.mobileprovision", "auth.json", ".credentials.json",
}

// SecretPath matches a Git path, including a directory whose name matches one of the patterns.
func SecretPath(name string) bool {
	for part := range strings.SplitSeq(name, "/") {
		excluded := false
		for _, pattern := range SecretExcludes {
			glob, exception := strings.CutPrefix(pattern, "!")
			if matched, _ := path.Match(glob, part); matched {
				excluded = !exception
			}
		}
		if excluded {
			return true
		}
	}
	return false
}
