package daemon

import (
	"os"

	"github.com/handline/handline/go/internal/chats"
)

// personsChats is where this machine keeps the person's own Claude Code and Codex chats, never an agent's account folder.
func (d *Daemon) personsChats() chats.Roots {
	home, _ := os.UserHomeDir()
	return chats.RootsOf(home, d.cfg.Home, os.Getenv)
}
