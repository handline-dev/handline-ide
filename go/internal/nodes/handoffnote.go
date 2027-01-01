package nodes

import (
	"encoding/base64"
	"errors"
	"path/filepath"
	"strconv"

	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/paths"
)

// ReadHandoffNote reads one ask's runner file without updating the main computer's copy.
func (r *Registry) ReadHandoffNote(agent string, ask int64) ([]byte, error) {
	node, err := r.SessionNode(agent)
	if err != nil {
		return nil, err
	}
	if node == "" {
		return nil, errors.New("the agent has no runner session")
	}
	home, err := r.runnerHome(node)
	if err != nil {
		return nil, err
	}
	localDir := paths.AgentDir(r.Home, agent)
	rel, err := homefiles.Rel(r.Home, localDir)
	if err != nil {
		return nil, err
	}
	got, err := r.Quick(node, "runner.file", map[string]any{"op": "read", "dir": filepath.Join(home, rel),
		"rel": filepath.Base(paths.HandoffNoteFile(r.Home, agent, ask)), "off": "0", "n": strconv.Itoa(fileon.Chunk)})
	if err != nil {
		return nil, err
	}
	text, ok := got["data"].(string)
	if !ok {
		return nil, errors.New("the runner did not return the note")
	}
	return base64.StdEncoding.DecodeString(text)
}
