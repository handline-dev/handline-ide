package weblogin

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
)

// childEnv is the whole environment the child gets: the path, the home, the user's name (agent.UserName) and the account's config directory.
func childEnv(vendor, configDir string) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), team.ConfigDirEnv(vendor) + "=" + configDir}
	if u := agent.UserName(); u != "" {
		env = append(env, "USER="+u, "LOGNAME="+u)
	}
	return env
}

// prepareConfig keeps the active path for an account with no credential.
func (m *Manager) prepareConfig(r *run) (string, error) {
	hold := team.HoldAccountLogin(m.Home, r.account)
	if hold == nil {
		return "", errors.New("another account login is being updated")
	}
	r.releaseConfig = hold.Release
	if team.AccountVendor(m.Home, r.account) != r.vendor {
		return "", errors.New("the account's vendor changed")
	}
	dir, err := team.AccountConfigDir(m.Home, r.account)
	if err != nil {
		return "", err
	}
	if in, known := team.CredentialPresent(r.vendor, dir); in || !known {
		staged, err := team.NewLoginCandidate(m.Home, r.account, r.vendor, dir)
		if err != nil {
			return "", fmt.Errorf("the account's candidate config directory cannot be made: %w", err)
		}
		r.candidate, r.previous = staged, dir
		return staged.Dir, nil
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", errors.New("the account's config directory cannot be made")
	}
	if err := team.LinkAccountConfig(m.Home, dir, r.vendor); err != nil {
		return "", fmt.Errorf("the account's shared config could not be linked: %w", err)
	}
	return dir, nil
}

func (m *Manager) finishLocal(r *run) {
	m.discardCandidate(r)
	if r.releaseConfig != nil {
		r.releaseConfig()
	}
	close(r.ended)
}

func (m *Manager) discardCandidate(r *run) {
	if r.candidate == nil || r.promoted {
		return
	}
	run := m.Logout
	if run == nil {
		run = team.RunLogout
	}
	if err := r.candidate.Discard(run); err != nil && m.Log != nil {
		m.Log("  login: %s candidate cleanup: %v", r.account, err)
	}
}

// launch starts the child and the goroutines that read it. said gets what the login printed to answer with (printed), and is closed
// without it when stdout ends.
func (m *Manager) launch(r *run) (<-chan printed, error) {
	stdout, stderr, err := m.startChild(r)
	if err != nil {
		return nil, err
	}
	said := make(chan printed, 1)
	var readers sync.WaitGroup
	readers.Add(2)
	go func() {
		defer readers.Done()
		defer close(said)
		readPrinted(io.TeeReader(stdout, &r.out), r.givesCode, said)
	}()
	go func() {
		defer readers.Done()
		_, _ = io.Copy(&r.errs, stderr)
	}()
	go func() {
		readers.Wait() // the pipes must be read out before Wait closes them
		err := r.cmd.Wait()
		m.mu.Lock()
		r.reaped = true
		m.mu.Unlock()
		m.exited(r, err)
		m.mu.Lock()
		done := r.state == Done
		m.mu.Unlock()
		if done { // after the end, which a cancel or Close may make meanwhile; a CLI that has not run yet holds no model list
			m.fetchModels(r.account) // before the login counts as settled: it writes the account's files, and is a child process
		}
		m.finishLocal(r)
	}()
	go func() {
		select {
		case <-r.ended:
		case <-m.wait(MaxRun): // the login ends here, not when the reaper runs: it waits for stdout, which a grandchild may hold open
			m.end(r, Failed, "the login was not finished within 10 minutes")
			m.kill(r)
		}
	}()
	return said, nil
}

// startChild makes checking cancellation and recording the child one operation.
func (m *Manager) startChild(r *run) (io.Reader, io.Reader, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if !r.active() || m.closing {
		return nil, nil, errors.New("login already ended")
	}
	stdin, err := r.cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	stdout, err := r.cmd.StdoutPipe()
	if err != nil {
		stdin.Close()
		return nil, nil, err
	}
	stderr, err := r.cmd.StderrPipe()
	if err != nil {
		stdin.Close()
		stdout.Close()
		return nil, nil, err
	}
	if err := r.cmd.Start(); err != nil {
		return nil, nil, err
	}
	r.stdin, r.pid = stdin, r.cmd.Process.Pid
	return stdout, stderr, nil
}

// fetchModels has the account's CLI fetch its model list when it holds none, so the model menu offers that tool's models.
func (m *Manager) fetchModels(account string) {
	if err := team.FetchModelList(m.Home, account); err != nil && m.Log != nil {
		m.Log("  login: %s model list: %v", account, err)
	}
}

// exited ends the login with what the child's exit, the credential and the logged-in account say.
func (m *Manager) exited(r *run, werr error) {
	accts := team.Accounts{Home: m.Home}
	if r.candidate == nil {
		accts.CredentialChanged(r.account) // an in-place login may have written one even if it ended early
	}
	m.mu.Lock()
	settled := !r.active()
	m.mu.Unlock()
	if settled { // ended already (no URL, cancelled, timed out, closed): the exit says nothing more, and reads no account files
		return
	}
	if werr != nil {
		out := r.out.String()
		if r.givesCode { // its stdout holds the code, which is for its starter only
			out = ""
		}
		m.end(r, Failed, failedWhy(r.errs.String(), out))
		return
	}
	if r.candidate != nil {
		if in, known := team.CredentialPresent(r.vendor, r.candidate.Dir); !known || !in {
			m.end(r, Failed, "no usable credential was there after the login")
		} else if why := accts.WrongCandidateLogin(r.account, r.vendor, r.previous, r.candidate.Dir); why != "" {
			m.end(r, Failed, why)
		} else {
			m.end(r, Done, "")
		}
		return
	}
	if in, known := accts.LoginState(r.account); known && !in {
		m.end(r, Failed, "no usable credential was there after the login")
		return
	}
	if why := accts.WrongLogin(r.account); why != "" {
		m.end(r, Failed, why)
		return
	}
	m.end(r, Done, "")
}

// promote commits the candidate while end still holds the manager lock.
func (m *Manager) promote(r *run) (state, reason string) {
	if m.closing {
		return Cancelled, ""
	}
	if err := r.candidate.Promote(); err != nil {
		return Failed, "the new login could not be made active: " + err.Error()
	}
	r.promoted = true
	accts := team.Accounts{Home: m.Home}
	accts.CredentialChanged(r.account)
	_ = accts.WrongLogin(r.account) // records the confirmed identity if the account had none saved
	return Done, ""
}

// Killing a login's group is asked again every killAgain until its child is reaped, at most killTries times.
const (
	killAgain = 25 * time.Millisecond
	killTries = 200
)

// kill ends the child's whole process group; the CLI ignores SIGTERM for about a second. A group killed while one of it forks can miss
// the process being made (macOS), which then holds stdout so the reaper never runs: the group is killed again until the child is reaped,
// as a session's is (groupGone). A child already waited for is left alone: its number may be some other process group's by now.
func (m *Manager) kill(r *run) {
	if !m.signalGroup(r) {
		return
	}
	m.mu.Lock()
	again := !r.killing
	r.killing = true
	m.mu.Unlock()
	if !again {
		return // a kill already asks again
	}
	go func() {
		tick := time.NewTicker(killAgain)
		defer tick.Stop()
		for range killTries {
			select {
			case <-r.ended:
				return
			case <-tick.C:
				if !m.signalGroup(r) {
					return
				}
			}
		}
	}()
}

// signalGroup sends SIGKILL to the child's process group unless it has been reaped, and says whether it did.
func (m *Manager) signalGroup(r *run) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r.pid <= 0 || r.reaped {
		return false
	}
	signal := m.Signal
	if signal == nil {
		signal = func(pid int, sig syscall.Signal) error { return syscall.Kill(-pid, sig) }
	}
	_ = signal(r.pid, syscall.SIGKILL)
	return true
}

// LogOutLocal settles an in-progress login on this machine before logging out.
// Registration stays blocked until the logout finishes.
func (m *Manager) LogOutLocal(account string, logout func() error) error {
	m.mu.Lock()
	if m.loggingOut[account] {
		m.mu.Unlock()
		return &Refusal{account + " is still logging out"}
	}
	if m.loggingOut == nil {
		m.loggingOut = make(map[string]bool)
	}
	m.loggingOut[account] = true
	run := m.byAcct[account]
	m.mu.Unlock()
	defer func() {
		m.mu.Lock()
		delete(m.loggingOut, account)
		m.mu.Unlock()
	}()
	if run != nil && run.node == "" {
		_ = m.Cancel(run.id)
		if !m.Settle(run.id) {
			return &Refusal{"the previous login is still stopping"}
		}
	}
	return logout()
}
