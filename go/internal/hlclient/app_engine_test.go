package hlclient

import (
	"path/filepath"
	"strings"
	"testing"
)

// The runner binds a socket inside the engine's home: a full cluster id in the home's name must not push the path past what a unix
// socket holds, for a 30-character user name.
func TestAppEngineHomeKeepsTheRunnerSocketShort(t *testing.T) {
	const cluster = "54d1776b-335d-426a-a9f5-55aecc0b1ed6"
	home := "/Users/" + strings.Repeat("u", 30) + "/.handline"
	engine := AppEngineHome(home, cluster)
	if filepath.Base(engine) != "54d1776b" {
		t.Fatalf("engine home %s", engine)
	}
	socket := filepath.Join(engine, ".s0123456789", "s")
	if len(socket) >= 104 {
		t.Fatalf("socket path of %d characters: %s", len(socket), socket)
	}
}
