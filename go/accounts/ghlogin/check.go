package ghlogin

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"time"

	"github.com/handline/handline/go/data/github"
)

type checked struct {
	snapshot github.Snapshot
	state    string
}

// CheckAll verifies each local connection without logging any output from GitHub.
func (m *Manager) CheckAll(ctx context.Context) {
	m.checkRun.Lock()
	defer m.checkRun.Unlock()
	m.cleanPending()
	bin := m.GH
	// A scratch daemon must use an explicit stand-in rather than the user's gh and Keychain.
	if bin == "" && os.Getenv("HANDLINE_TEST_ROOT") != "" && os.Getenv("HANDLINE_LIVE") != "1" {
		return
	}
	if bin == "" {
		var err error
		bin, err = exec.LookPath("gh")
		if err != nil {
			return
		}
	}
	connections, _ := github.Inventory(m.Home)
	for person := range connections {
		if ctx.Err() != nil {
			return
		}
		snapshot, ok, err := github.SnapshotOf(m.Home, person)
		if err != nil || !ok {
			continue
		}
		state, who := checkAccount(ctx, bin, github.Dir(m.Home, person))
		if state == "" {
			continue
		}
		current, applied, err := github.ApplyChecked(m.Home, person, snapshot, who)
		if err != nil || !applied {
			continue
		}
		m.checkMu.Lock()
		if m.checks == nil {
			m.checks = map[string]checked{}
		}
		previous := m.checks[person]
		m.checks[person] = checked{snapshot: current, state: state}
		changed := previous.state != state || !previous.snapshot.Matches(current)
		m.checkMu.Unlock()
		if changed && m.CheckChanged != nil {
			m.CheckChanged(person)
		}
	}
}

func (m *Manager) cleanPending() {
	people, err := github.PendingPeople(m.Home)
	if err != nil {
		return
	}
	for _, person := range people {
		m.mu.Lock()
		r := m.byPerson[person]
		if !m.dropping[person] && (r == nil || r.Machine != "" || r.State != Waiting) {
			_ = github.CleanPending(m.Home, person)
		}
		m.mu.Unlock()
	}
}

// CheckOf returns only a check of the same folder the current report names.
func (m *Manager) CheckOf(person string, who github.Who) string {
	snapshot, ok, err := github.SnapshotOf(m.Home, person)
	if err != nil || !ok || snapshot.Who != who {
		return ""
	}
	m.checkMu.Lock()
	defer m.checkMu.Unlock()
	check := m.checks[person]
	if !check.snapshot.Matches(snapshot) {
		return ""
	}
	return check.state
}

func checkAccount(parent context.Context, bin, dir string) (string, *github.Who) {
	ctx, cancel := context.WithTimeout(parent, time.Minute)
	defer cancel()
	cmd := accountCommand(ctx, bin, "api", "user", "-i")
	cmd.Env, cmd.Dir = env(dir), dir
	out, _ := cmd.Output() // gh exits nonzero for 401 too; only its HTTP response is evidence
	reader := bufio.NewReader(bytes.NewReader(out))
	line, err := reader.ReadString('\n')
	if err != nil {
		return "", nil
	}
	fields := strings.Fields(line)
	if len(fields) < 2 || !strings.HasPrefix(fields[0], "HTTP/") {
		return "", nil
	}
	status, requestID := fields[1], false
	for {
		line, err = reader.ReadString('\n')
		if err != nil {
			return "", nil
		}
		if strings.TrimSpace(line) == "" {
			break
		}
		name, value, ok := strings.Cut(line, ":")
		if ok && strings.EqualFold(strings.TrimSpace(name), "X-GitHub-Request-Id") && strings.TrimSpace(value) != "" {
			requestID = true
		}
	}
	if status == "401" && requestID {
		return "refused", nil
	}
	if status != "200" {
		return "", nil
	}
	var who github.Who
	if err := json.NewDecoder(reader).Decode(&who); err != nil || who.ID <= 0 || who.Login == "" {
		return "", nil
	}
	return "taken", &who
}

// accountCommand prevents gh from invoking the macOS Keychain helper, even for a damaged login folder.
func accountCommand(ctx context.Context, bin string, args ...string) *exec.Cmd {
	if runtime.GOOS == "darwin" {
		profile := `(version 1)(allow default)(deny process-exec (literal "/usr/bin/security"))`
		return exec.CommandContext(ctx, "/usr/bin/sandbox-exec", append([]string{"-p", profile, bin}, args...)...)
	}
	return exec.CommandContext(ctx, bin, args...)
}
