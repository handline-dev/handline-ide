package main

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/agentctl/agent/codex"
	"github.com/handline/handline/go/kit/lock"
)

// codexStatus is the status a codex hook event leaves its session in; the other events leave it as it is.
var codexStatus = map[string]string{"SessionStart": "idle", "UserPromptSubmit": "busy", "Stop": "idle", "StopFailure": "idle"}

// codexSession keeps the record of the codex session this hook runs under, in the shape Claude Code keeps its own, which the daemon
// reads to know the session runs: <CODEX_HOME>/handline-sessions/<codex pid>.json. Nothing when no codex runs this hook.
func codexSession(event string, raw map[string]any) {
	status, home := codexStatus[event], os.Getenv("CODEX_HOME")
	if status == "" || home == "" {
		return
	}
	pid := ancestorNamed(os.Getppid(), "codex", psParent)
	if pid == 0 {
		return
	}
	if cwd, _ := raw["cwd"].(string); cwd == "" { // a hook runs in its session's folder
		if wd, err := os.Getwd(); err == nil {
			raw = map[string]any{"cwd": wd, "session_id": raw["session_id"]} // only these two are kept
		}
	}
	_ = keepCodexSession(filepath.Join(home, codex.SessionsDir), pid, event, raw, time.Now())
}

// keepCodexSession writes pid's record in dir whole (a reader never sees half of it): the cwd and session id the event names over the
// ones kept, the event's status, and now. A session's start first drops the records of sessions no longer running.
func keepCodexSession(dir string, pid int, event string, raw map[string]any, now time.Time) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if event == "SessionStart" {
		names, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, name := range names {
			if p, err := strconv.Atoi(strings.TrimSuffix(filepath.Base(name), ".json")); err == nil && p != pid && !lock.Alive(p) {
				_ = os.Remove(name)
			}
		}
	}
	file := filepath.Join(dir, strconv.Itoa(pid)+".json")
	rec := map[string]any{}
	if b, err := os.ReadFile(file); err == nil {
		_ = json.Unmarshal(b, &rec)
	}
	if cwd, _ := raw["cwd"].(string); cwd != "" {
		rec["cwd"] = cwd
	}
	if id, _ := raw["session_id"].(string); id != "" {
		rec["sessionId"] = id
	}
	rec["status"], rec["updatedAt"] = codexStatus[event], now.UnixMilli()
	b, err := json.Marshal(rec)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, strconv.Itoa(pid)+".*.tmp") // its own, so two hooks at once never write one file
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.Write(b)
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	return os.Rename(tmp.Name(), file)
}

// ancestorNamed is the nearest of pid and its ancestors whose executable is named name, 0 when none is: a CLI may start its hooks
// through a shell.
func ancestorNamed(pid int, name string, parent func(pid int) (ppid int, exe string, ok bool)) int {
	for depth := 0; pid > 1 && depth < 16; depth++ {
		ppid, exe, ok := parent(pid)
		if !ok {
			return 0
		}
		if filepath.Base(exe) == name {
			return pid
		}
		pid = ppid
	}
	return 0
}

// psParent is pid's parent and executable, as ps says.
func psParent(pid int) (int, string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ps", "-o", "ppid=,comm=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0, "", false
	}
	f := strings.Fields(string(out))
	if len(f) < 2 {
		return 0, "", false
	}
	ppid, err := strconv.Atoi(f[0])
	if err != nil {
		return 0, "", false
	}
	return ppid, strings.Join(f[1:], " "), true
}
