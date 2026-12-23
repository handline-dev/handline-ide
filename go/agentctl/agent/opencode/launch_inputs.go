package opencode

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"strconv"
	"strings"
)

// DebugConfigBaseURL selects the configured provider's last base URL while
// ignoring configuration writable by the session itself.
func DebugConfigBaseURL(input io.Reader, provider, worktree, gitDir string) (string, error) {
	var sources []struct {
		Type string `json:"type"`
		Path string `json:"path"`
		Info struct {
			Model struct {
				ProviderID string `json:"providerID"`
			} `json:"model"`
			Providers map[string]struct {
				Settings struct {
					BaseURL *string `json:"baseURL"`
				} `json:"settings"`
			} `json:"providers"`
		} `json:"info"`
	}
	decoder := json.NewDecoder(input)
	if err := decoder.Decode(&sources); err != nil || sources == nil {
		return "", errors.New("invalid debug config")
	}
	var extra struct{}
	if decoder.Decode(&extra) != io.EOF {
		return "", errors.New("invalid debug config")
	}
	roots := make([]string, 0, 2)
	for _, root := range []string{worktree, gitDir} {
		if root == "" {
			continue
		}
		if !filepath.IsAbs(root) {
			return "", errors.New("invalid sandbox root")
		}
		canonical, err := filepath.EvalSymlinks(root)
		if err != nil {
			return "", errors.New("cannot resolve sandbox root")
		}
		roots = append(roots, canonical)
	}
	allowed := func(path string) (bool, error) {
		if path == "" {
			return true, nil
		}
		if !filepath.IsAbs(path) {
			return false, errors.New("invalid config source path")
		}
		canonical, err := filepath.EvalSymlinks(path)
		if err != nil {
			return false, errors.New("cannot resolve config source")
		}
		for _, root := range roots {
			rel, err := filepath.Rel(root, canonical)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return false, nil
			}
		}
		return true, nil
	}
	permitted := make([]bool, len(sources))
	for index, source := range sources {
		var err error
		permitted[index], err = allowed(source.Path)
		if err != nil {
			return "", err
		}
	}
	if provider == "" {
		for index, source := range sources {
			if permitted[index] && source.Info.Model.ProviderID != "" {
				provider = source.Info.Model.ProviderID
			}
		}
	}
	var baseURL string
	for index, source := range sources {
		if !permitted[index] {
			continue
		}
		if entry, ok := source.Info.Providers[provider]; ok && entry.Settings.BaseURL != nil {
			baseURL = *entry.Settings.BaseURL
		}
	}
	return baseURL, nil
}

// ListenerPorts parses lsof -Fn output. Listeners started later and processes
// belonging to other users may not appear in the snapshot.
func ListenerPorts(input io.Reader) ([]int, error) {
	var ports []int
	seen := make(map[int]bool)
	scanner := bufio.NewScanner(input)
	for scanner.Scan() {
		line := scanner.Text()
		if !strings.HasPrefix(line, "n") {
			continue
		}
		index := strings.LastIndexByte(line, ':')
		if index < 0 {
			return nil, errors.New("invalid listener address")
		}
		port, err := strconv.Atoi(line[index+1:])
		if err != nil || port < 1 || port > 65535 {
			return nil, errors.New("invalid listener port")
		}
		if !seen[port] {
			seen[port] = true
			ports = append(ports, port)
		}
	}
	if scanner.Err() != nil {
		return nil, errors.New("cannot read listeners")
	}
	return ports, nil
}
