package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/agent/opencode"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/paths"
)

func opencodeChat(client *hlclient.Client, args []string) (int, bool) {
	parsed, ok := parse(args, []string{"--exe", "--config", "--resume", "--preamble", "--sandbox"}, nil, nil)
	if !ok || len(parsed.pos) != 0 || parsed.opts["--exe"] == "" {
		return 0, false
	}
	encoded, err := opencodeConfig(client.Home, os.Getenv("HANDLINE_AGENT"), parsed.opts["--config"], parsed.opts["--preamble"])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	var launch opencode.SandboxLaunch
	if err := json.Unmarshal([]byte(parsed.opts["--sandbox"]), &launch); err != nil {
		fmt.Fprintln(os.Stderr, "invalid opencode sandbox")
		return 1, true
	}
	var config struct {
		Instructions []string `json:"instructions"`
	}
	_ = json.Unmarshal(encoded, &config)
	instructions := ""
	if len(config.Instructions) > 0 {
		instructions = config.Instructions[0]
	}
	command, err := opencode.NewSandboxedCommand(parsed.opts["--exe"], launch, instructions, os.Environ(), string(encoded))
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	defer command.Close()
	if err := opencode.BridgeCommand(os.Stdin, os.Stdout, command.Cmd, parsed.opts["--resume"], os.Getenv("HANDLINE_LAUNCH")); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1, true
	}
	return 0, true
}

func opencodeConfig(home, name, raw, preamble string) ([]byte, error) {
	var config map[string]any
	if err := json.Unmarshal([]byte(raw), &config); err != nil || config == nil {
		return nil, fmt.Errorf("invalid opencode configuration")
	}
	if preamble != "" {
		file, err := writeOpencodeInstructions(home, name, preamble)
		if err != nil {
			return nil, err
		}
		config["instructions"] = []string{file}
	}
	return json.Marshal(config)
}

func writeOpencodeInstructions(home, name, preamble string) (string, error) {
	if name == "" {
		return "", fmt.Errorf("agent identity is missing")
	}
	file := filepath.Join(paths.AgentDir(home, name), "opencode-instructions.md")
	temp, err := os.CreateTemp(filepath.Dir(file), ".opencode-instructions-*")
	if err != nil {
		return "", err
	}
	defer os.Remove(temp.Name())
	_, err = temp.WriteString(preamble)
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp.Name(), file)
	}
	return file, err
}
