// Package sessionrecord finds a running CLI's own session record.
package sessionrecord

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/handline/handline/go/kit/lock"
)

type Record struct {
	Pid        int
	SessionID  string
	Status     string
	WaitingFor string
	UpdatedAt  int64
}

type Lookup int

const (
	None Lookup = iota
	Found
	Unknown
)

// Find chooses the newest live record in the worktree whose process is accepted by mine.
func Find(dir, worktree string, mine func(int) bool) (Record, Lookup) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return Record{}, None
	}
	if err != nil {
		return Record{}, Unknown
	}
	best, unknown := Record{}, false
	var bestAt int64
	for _, entry := range entries {
		name := entry.Name()
		pid, err := strconv.Atoi(strings.TrimSuffix(name, ".json"))
		if !strings.HasSuffix(name, ".json") || err != nil || pid <= 0 || !lock.Alive(pid) {
			continue
		}
		if mine != nil && !mine(pid) {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		var rec struct {
			Cwd        string `json:"cwd"`
			SessionID  string `json:"sessionId"`
			Status     string `json:"status"`
			WaitingFor string `json:"waitingFor"`
			UpdatedAt  int64  `json:"updatedAt"`
		}
		if err != nil || json.Unmarshal(data, &rec) != nil {
			unknown = true
			continue
		}
		if !sameDir(rec.Cwd, worktree) {
			continue
		}
		if best.Pid == 0 || rec.UpdatedAt > bestAt {
			best, bestAt = Record{Pid: pid, SessionID: rec.SessionID, Status: rec.Status, WaitingFor: rec.WaitingFor, UpdatedAt: rec.UpdatedAt}, rec.UpdatedAt
		}
	}
	if unknown {
		return Record{}, Unknown
	}
	if best.Pid != 0 {
		return best, Found
	}
	return Record{}, None
}

func sameDir(first, second string) bool {
	if first == "" || second == "" {
		return false
	}
	resolvedFirst, errFirst := filepath.EvalSymlinks(first)
	resolvedSecond, errSecond := filepath.EvalSymlinks(second)
	if errFirst != nil || errSecond != nil {
		return filepath.Clean(first) == filepath.Clean(second)
	}
	return resolvedFirst == resolvedSecond
}
