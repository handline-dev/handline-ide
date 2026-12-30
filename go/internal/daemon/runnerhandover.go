package daemon

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/data/agenthost"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/scheduler/lifecycle"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

func (d *Daemon) replaceRunnerSessions() {
	d.replaceRunnerSessionsWith(d.keepRunnerSessions)
}

func (d *Daemon) replaceRunnerSessionsWith(keep func() error) {
	if err := keep(); err != nil {
		d.cfg.Log("master: the local sessions could not be kept for the runner: %v", err)
		if removeErr := os.Remove(runner.StateFile(d.cfg.Home)); removeErr != nil && !errors.Is(removeErr, os.ErrNotExist) {
			d.cfg.Log("master: the old runner sessions could not be removed: %v", removeErr)
		}
	}
}

func (d *Daemon) keepRunnerSessions() error {
	open, err := db.OpenSessionsHere(d.db)
	if err != nil {
		return err
	}
	host := d.cfg.Terminal
	if host == nil {
		host = agenthost.Dynamic(d.cfg.Home)
	}
	terminal := term.New(host, nil)
	launcher := &lifecycle.Launcher{Q: d.db, Home: d.cfg.Home}
	sessions := make([]runner.MainSession, 0, len(open))
	for _, item := range open {
		pid := terminal.PanePid(item.Terminal)
		folder, err := db.RecordedWorktree(d.db, item.Agent)
		if err != nil {
			d.cfg.Log("master: the worktree of %s could not be read: %v", item.Agent, err)
		}
		memory, err := launcher.MemoryDir(item.Agent)
		memoryUnknown := err != nil
		if err != nil {
			d.cfg.Log("master: the memory of %s could not be read and will not be sent until the next launch: %v", item.Agent, err)
			memory = ""
		}
		agentDir, err := filepath.Rel(d.cfg.Home, paths.AgentDir(d.cfg.Home, item.Agent))
		if err != nil {
			d.cfg.Log("master: the folder of %s could not be read: %v", item.Agent, err)
			agentDir = ""
		}
		if memory != "" {
			memory, err = filepath.Rel(d.cfg.Home, memory)
			if err != nil {
				d.cfg.Log("master: the memory of %s could not be read and will not be sent until the next launch: %v", item.Agent, err)
				memory = ""
				memoryUnknown = true
			}
		}
		sessions = append(sessions, runner.MainSession{Agent: item.Agent, Handle: item.Terminal, Pid: pid,
			Folder: worktreepaths.RecordedPath(folder), AgentDir: agentDir, Memory: memory, MemoryUnknown: memoryUnknown})
	}
	return runner.KeepMainSessions(d.cfg.Home, sessions)
}
