package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"

	"github.com/handline/handline/go/agentctl/agentstart"
)

// useAgentStart installs the helper app the installed app carries beside this program into home and starts agents' programs through it,
// on macOS. A tmux server already up keeps the name it started under until it next starts.
func useAgentStart(home string) {
	if runtime.GOOS != "darwin" {
		return
	}
	exe, err := os.Executable()
	if err != nil {
		return
	}
	if app, err := agentstart.Use(filepath.Dir(exe), home); err != nil {
		log.Printf("handlined: agents' programs start under the app's own name: the Handline Agent helper is not installed: %v", err)
	} else if app == "" {
		log.Printf("handlined: agents' programs start under the app's own name: no Handline Agent helper is carried or installed")
	}
}
