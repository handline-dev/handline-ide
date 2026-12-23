// Package chatcarry finds the person's own Claude Code chats, the ones a new workspace's lead carries on from: a chat is a session file
// under the person's own config (~/.claude), not under one of Handline's accounts.
package chatcarry

import (
	"os"
	"path/filepath"
	"regexp"
)

// ID is what a session id looks like: the name of its file.
var ID = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// Config is the person's own Claude Code config folder under their home folder.
func Config(userHome string) string { return filepath.Join(userHome, ".claude") }

// Find is the file of chat id in the person's own config, "" when there is none (or id is no session id). A chat belongs to its project
// folder, whose name is its folder's; the match is by id across them.
func Find(userHome, id string) string {
	if !ID.MatchString(id) {
		return ""
	}
	found, _ := filepath.Glob(filepath.Join(Config(userHome), "projects", "*", id+".jsonl"))
	for _, p := range found {
		if fi, err := os.Lstat(p); err == nil && fi.Mode().IsRegular() {
			return p
		}
	}
	return ""
}
