package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestOpencodeInstructionsKeepStablePath(t *testing.T) {
	home := t.TempDir()
	agentDir := paths.AgentDir(home, "a1")
	if err := os.MkdirAll(agentDir, 0700); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"first", "updated"} {
		encoded, err := opencodeConfig(home, "a1", `{"model":"local/model"}`, text)
		if err != nil {
			t.Fatal(err)
		}
		var config struct {
			Model        string   `json:"model"`
			Instructions []string `json:"instructions"`
		}
		if err := json.Unmarshal(encoded, &config); err != nil || config.Model != "local/model" || len(config.Instructions) != 1 || config.Instructions[0] != filepath.Join(agentDir, "opencode-instructions.md") {
			t.Fatalf("config %s, error %v", encoded, err)
		}
		contents, err := os.ReadFile(config.Instructions[0])
		if err != nil || string(contents) != text {
			t.Fatalf("instructions %q, error %v", contents, err)
		}
	}
}
