// Package weblogin runs an account's login for the web page: the vendor's login command as a plain child with no terminal. The
// daemon reads the authorize URL off its stdout and answers it; the person opens it elsewhere. The child's output is never kept or
// logged, only that URL is handed on (and a device login's one-time code, to its starter only), and no credential is read: the end of a
// login is told by the account's credential being there.
package weblogin

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// The login states the accounts topic reports.
const (
	Waiting   = "waiting"
	CodeSent  = "code_sent"
	Done      = "done"
	Failed    = "failed"
	Cancelled = "cancelled"
)

const (
	// URLWait is how long the child has to print its URL.
	URLWait = 20 * time.Second
	// MaxRun is how long a login may run before it is killed.
	MaxRun = 10 * time.Minute
)

// Refusal is why a login was not started or went no further; the method turns it into a refusal with gate `state`.
type Refusal struct{ Reason string }

func (r *Refusal) Error() string { return r.Reason }

// Login is a login as the accounts topic reports it.
type Login struct {
	ID    string
	State string
	// Account is the account the login is for, given by ByID.
	Account string
	// Machine is the node the login runs on, "" for this one.
	Machine string
	URL     string // while waiting
	// DeviceCode is a device login's one-time code, for the person to type at URL: given by Start and ByID only while waiting, never by Of,
	// Changed or a log.
	DeviceCode string
	// BrowserOpened: the CLI opened its own sign-in page in this machine's browser, which comes back to it by itself and ends the login
	// with no code; URL is then the fallback page, whose code account.login_code brings back. Given by Start and ByID while waiting.
	BrowserOpened bool
	// Reason is why the login failed, one plain line; empty otherwise.
	Reason string
	// Seq numbers the moves of all logins in the order they were made, on a login handed to Changed; it is 0 elsewhere.
	Seq uint64
}

// Manager starts, ends and remembers logins.
type Manager struct {
	Home string
	// Self is this machine's node id: a login asked for on it is this machine's.
	Self string
	// Remote runs the logins asked for on another machine; nil refuses them.
	Remote Remote
	// Every is how often a login on another machine is asked how it is; zero is Every.
	Every time.Duration
	// Wait is a timer channel; nil is time.After. Tests give one they fire.
	Wait func(time.Duration) <-chan time.Time
	// Lookup finds the login command; nil is exec.LookPath.
	Lookup func(name string) (string, error)
	// Changed is told the account whose login state moved, after it moved, and the login as it was left by that move (no URL): what is
	// announced is the state the move made, not whatever the login is by the time the announcement is made; nil is none. Calls may overlap
	// and arrive out of order: Login.Seq says which move came first.
	Changed func(account string, login Login)
	// Signal sends sig to the process group of pid; nil is syscall.Kill(-pid, sig). Tests give one that records.
	Signal func(pid int, sig syscall.Signal) error
	// Log is told each login's end in one line, never its URL or code; nil logs nothing.
	Log func(format string, args ...any)

	mu      sync.Mutex
	byID    map[string]*run
	byAcct  map[string]*run
	closing bool
	seq     uint64          // the last move's number, taken under mu
	unused  map[string]bool // the accounts Added with no login of theirs ended done since
}

type run struct {
	id, account string
	node        string // the machine the login runs on, "" for this one
	remoteID    string // its id there
	state, url  string
	givesCode   bool     // a device login: it prints a code to type at its URL and takes none back
	opensPage   bool     // the CLI opens its own sign-in page here, which comes back to it by itself
	deviceCode  string   // that code while waiting
	reason      string   // why it failed, once it has
	out, errs   lastLine // the last line the child printed on stdout, on stderr
	cmd         *exec.Cmd
	stdin       io.Writer     // the child's, kept open for the code and closed when the child is reaped
	pid         int           // the child's, once started; it leads its own process group
	reaped      bool          // the child has been waited for: its number is free and is never signalled again
	killing     bool          // a kill asks again until the child is reaped
	ended       chan struct{} // closed once the child is reaped
}

func (m *Manager) wait(d time.Duration) <-chan time.Time {
	if m.Wait != nil {
		return m.Wait(d)
	}
	return time.After(d)
}

// childEnv is the whole environment the child gets: the path, the home, the user's name (agent.UserName) and the account's config directory.
func childEnv(vendor, configDir string) []string {
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + os.Getenv("HOME"), team.ConfigDirEnv(vendor) + "=" + configDir}
	if u := agent.UserName(); u != "" {
		env = append(env, "USER="+u, "LOGNAME="+u)
	}
	return env
}

// Start begins a login on the account on this machine and answers it once the child has printed its URL.
func (m *Manager) Start(account string) (Login, error) { return m.StartOn(account, "") }

// StartOn is Start on machine node ("" or Self is this one).
func (m *Manager) StartOn(account, node string) (Login, error) {
	if paths.AccountKey(m.Home, account) == "" { // its folder is its row's: a login cannot make one
		return Login{}, &Refusal{"no account " + account + ": add it first"}
	}
	vendor := team.AccountVendor(m.Home, account)
	if _, ok := team.WebLoginArgv(vendor); !ok {
		return Login{}, &Refusal{fmt.Sprintf("a web login is not available for the %s vendor", vendor)}
	}
	if node != "" && node != m.Self {
		return m.startRemote(account, node, vendor)
	}
	dir, err := team.AccountConfigDir(m.Home, account)
	if err != nil {
		return Login{}, &Refusal{err.Error()}
	}
	return m.StartIn(account, vendor, dir)
}

// StartIn begins a login on account in its config folder dir, as Start does on this machine; a runner, which keeps no account rows,
// starts the logins its master asks for this way.
func (m *Manager) StartIn(account, vendor, dir string) (Login, error) {
	argv, ok := team.WebLoginArgv(vendor)
	if !ok {
		return Login{}, &Refusal{fmt.Sprintf("a web login is not available for the %s vendor", vendor)}
	}
	lookup := m.Lookup
	if lookup == nil {
		lookup = exec.LookPath
	}
	bin, err := lookup(argv[0])
	if err != nil {
		return Login{}, &Refusal{argv[0] + " is not installed"}
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Login{}, &Refusal{"the account's config directory cannot be made"}
	}

	r := &run{id: newID(), account: account, state: Waiting, givesCode: team.WebLoginGivesCode(vendor), opensPage: team.WebLoginOpensBrowser(vendor), ended: make(chan struct{})}
	r.cmd = exec.Command(bin, argv[1:]...)
	r.cmd.Env = childEnv(vendor, dir)
	r.cmd.Dir = dir
	r.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := m.register(r); err != nil {
		return Login{}, err
	}

	said, err := m.launch(r)
	if err != nil {
		m.end(r, Failed, "the login could not be started")
		return Login{}, &Refusal{"the login could not be started"}
	}
	select {
	case p, open := <-said:
		if open && p.url != "" {
			m.mu.Lock()
			waiting := r.state == Waiting // a child that printed its URL and died at once, was cancelled, or was sent a code is not waiting
			var moved Login
			if waiting {
				r.url, r.deviceCode = p.url, p.code
				moved = m.moved(r)
			}
			why := r.reason
			m.mu.Unlock()
			if waiting {
				m.changed(account, moved)
				return Login{ID: r.id, State: Waiting, URL: p.url, DeviceCode: p.code, BrowserOpened: r.opensPage}, nil
			}
			if why == "" {
				why = "the login ended before it could be answered"
			}
			return Login{}, &Refusal{why}
		}
		m.end(r, Failed, "the login ended without giving a URL")
		m.kill(r)
		return Login{}, &Refusal{"the login ended without giving a URL"}
	case <-m.wait(URLWait):
		m.end(r, Failed, "the login gave no URL within 20 seconds")
		m.kill(r)
		return Login{}, &Refusal{"the login gave no URL within 20 seconds"}
	}
}

// register keeps r as its account's login, refused while the daemon stops or the account is logging in already.
func (m *Manager) register(r *run) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return &Refusal{"the daemon is stopping"}
	}
	if cur := m.byAcct[r.account]; cur != nil && cur.active() {
		return &Refusal{r.account + " is already logging in"}
	}
	if m.byID == nil {
		m.byID, m.byAcct = map[string]*run{}, map[string]*run{}
	}
	m.byID[r.id], m.byAcct[r.account] = r, r
	return nil
}

// launch starts the child and the goroutines that read it. said gets what the login printed to answer with (printed), and is closed
// without it when stdout ends.
func (m *Manager) launch(r *run) (<-chan printed, error) {
	stdin, err := r.cmd.StdinPipe() // kept open for the code; Wait closes it when the child is reaped
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	r.stdin = stdin
	m.mu.Unlock()
	stdout, err := r.cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	stderr, err := r.cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := r.cmd.Start(); err != nil {
		return nil, err
	}
	m.mu.Lock()
	r.pid = r.cmd.Process.Pid
	m.mu.Unlock()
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
		close(r.ended)
		m.mu.Lock()
		done := r.state == Done
		m.mu.Unlock()
		if done { // after the end, which a cancel or Close may make meanwhile; a CLI that has not run yet holds no model list
			m.fetchModels(r.account)
		}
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

// printed is what a login printed to answer with: its URL, and a device login's code.
type printed struct{ url, code string }

// ansi is a terminal colour or other escape sequence (CSI or OSC), which codex wraps its URL and code in.
var ansi = regexp.MustCompile(`\x1b\[[0-?]*[ -/]*[@-~]|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)`)

// deviceCode is a one-time code as codex prints it: groups of capitals and digits joined by dashes (AB12-CD3EF).
var deviceCode = regexp.MustCompile(`^[A-Z0-9]{4,}(?:-[A-Z0-9]{4,})+$`)

// readPrinted sends the first https:// word on r, with withCode the first code word after it, and then reads the rest out unread.
func readPrinted(r io.Reader, withCode bool, said chan<- printed) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 0, 64<<10), 1<<20)
	sc.Split(bufio.ScanWords) // a word, not a line: the URL is answered without waiting for its line to end
	var p printed
	sent := false
	for sc.Scan() {
		if sent {
			continue
		}
		switch w := ansi.ReplaceAllString(sc.Text(), ""); {
		case p.url == "" && strings.HasPrefix(w, "https://") && !textsafe.HasUnsafe(w):
			p.url = w
		case p.url != "" && withCode && deviceCode.MatchString(w):
			p.code = w
		}
		if p.url != "" && (!withCode || p.code != "") {
			said <- p
			sent = true
		}
	}
	_, _ = io.Copy(io.Discard, r)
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
	accts.CredentialChanged(r.account) // a cancelled login's process may still have written one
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

// SubscriptionURL is where a person without a Claude subscription gets one.
const SubscriptionURL = "https://claude.ai/upgrade"

// failedWhy is why a login whose command exited with an error failed, from the last line it printed on stderr, else on stdout.
func failedWhy(errs, out string) string {
	if strings.HasPrefix(out, "https://") { // the login link, not a reason
		out = ""
	}
	said := errs
	if said == "" {
		said = out
	}
	for _, line := range []string{errs, out} {
		if strings.Contains(strings.ToLower(line), "subscription") {
			return "this needs a Claude Pro or Max subscription: get one at " + SubscriptionURL + ", then log in again (" + line + ")"
		}
	}
	if said != "" {
		return "the login command exited with an error: " + said
	}
	return "the login command exited with an error"
}

// lastLine keeps the last non-blank line written to it, printable and at most 300 characters.
type lastLine struct {
	mu        sync.Mutex
	line, cur []byte
}

func (l *lastLine) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, b := range p {
		if b != '\n' {
			if len(l.cur) < 4096 {
				l.cur = append(l.cur, b)
			}
			continue
		}
		l.keep()
	}
	return len(p), nil
}

func (l *lastLine) keep() {
	if t := textsafe.Strip(textsafe.Oneline(ansi.ReplaceAllString(string(l.cur), ""))); t != "" {
		if r := []rune(t); len(r) > 300 {
			t = string(r[:300])
		}
		l.line = []byte(t)
	}
	l.cur = l.cur[:0]
}

// String is the last line, an unfinished one counted. Call it once the writers are done: it ends the unfinished line.
func (l *lastLine) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.keep()
	return string(l.line)
}

// end settles the login in its final state unless it already has one, says so and logs it. reason is why it failed.
func (m *Manager) end(r *run, state, reason string) {
	m.mu.Lock()
	first := r.active()
	var moved Login
	if first {
		r.state, r.url, r.deviceCode, r.reason = state, "", "", reason
		moved = m.moved(r)
		if state == Done {
			delete(m.unused, r.account)
		}
	}
	m.mu.Unlock()
	if !first {
		return
	}
	m.changed(r.account, moved)
	if m.Log != nil {
		if reason != "" {
			m.Log("  login: %s ended %s - %s", r.account, state, reason)
		} else {
			m.Log("  login: %s ended %s", r.account, state)
		}
	}
}

// active is a login that has not ended: it waits for the code or has been given it.
func (r *run) active() bool { return r.state == Waiting || r.state == CodeSent }

// moved is the login as the move just made left it, numbered after every move before it. The caller holds m.mu.
func (m *Manager) moved(r *run) Login {
	m.seq++
	return Login{ID: r.id, State: r.state, Machine: r.node, Reason: r.reason, Seq: m.seq}
}

func (m *Manager) changed(account string, l Login) {
	if m.Changed != nil {
		m.Changed(account, l)
	}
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

// ErrUnknown is a login id this daemon never issued.
var ErrUnknown = errors.New("no such login")

// Cancel kills the login's process group. A login that already ended is left as it is.
func (m *Manager) Cancel(id string) error {
	m.mu.Lock()
	r := m.byID[id]
	m.mu.Unlock()
	if r == nil {
		return ErrUnknown
	}
	m.end(r, Cancelled, "")
	m.kill(r)
	m.cancelThere(r)
	return nil
}

// codeMax is the longest code a login takes; the CLI's are a few dozen characters.
const codeMax = 4096

// ErrBadCode is a code that cannot be one line on the child's stdin.
var ErrBadCode = errors.New("the code is not one line of text")

// SendCode writes the one-time code and a newline to the child's stdin, once. The login moves to code_sent before the write, so a second
// code finds it not waiting. The code is written to that pipe and nowhere else: it is not kept, logged or put in any error.
func (m *Manager) SendCode(id, code string) error {
	if code == "" || len(code) > codeMax || strings.ContainsFunc(code, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return ErrBadCode
	}
	m.mu.Lock()
	r := m.byID[id]
	if r == nil {
		m.mu.Unlock()
		return ErrUnknown
	}
	if r.givesCode { // the person types the code at the URL; nothing comes back
		m.mu.Unlock()
		return &Refusal{"this login takes no code: type the one it gave at its page"}
	}
	here := r.node == ""
	if r.state != Waiting || r.url == "" || here && (r.stdin == nil || r.reaped) { // no URL handed out yet: the person has nothing to take a code from
		m.mu.Unlock()
		return &Refusal{"the login is not waiting for a code"}
	}
	r.state, r.url = CodeSent, ""
	stdin, moved := r.stdin, m.moved(r)
	m.mu.Unlock()
	m.changed(r.account, moved)
	if !here {
		return m.codeThere(r, code)
	}
	if _, err := io.WriteString(stdin, code+"\n"); err != nil {
		m.end(r, Failed, "the code could not be handed to the login")
		m.kill(r)
		return &Refusal{"the code could not be handed to the login"}
	}
	return nil
}

// Of is the account's latest login, nil when none was started.
func (m *Manager) Of(account string) *Login {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byAcct[account]
	if r == nil {
		return nil
	}
	return &Login{ID: r.id, State: r.state, Machine: r.node, URL: r.url, Reason: r.reason}
}

// ByID is the login with that id, a device login's code with it, for a retried start.
func (m *Manager) ByID(id string) (Login, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.byID[id]
	if r == nil {
		return Login{}, false
	}
	opened := r.opensPage && r.state == Waiting
	return Login{ID: r.id, State: r.state, Account: r.account, Machine: r.node, URL: r.url, DeviceCode: r.deviceCode, BrowserOpened: opened,
		Reason: r.reason}, true
}

// Added says account was just added with nothing logged in: it is Unused until a login of it ends done. Only this daemon's memory keeps
// it, so after a restart no account is Unused.
func (m *Manager) Added(account string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.unused == nil {
		m.unused = map[string]bool{}
	}
	m.unused[account] = true
}

// Unused is whether account was Added and no login of it has ended done since, nor runs now.
func (m *Manager) Unused(account string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if r := m.byAcct[account]; r != nil && r.active() {
		return false
	}
	return m.unused[account]
}

// Forget ends what Added said of account, once it is removed: an account added again by its name is marked anew.
func (m *Manager) Forget(account string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.unused, account)
}

// Settle waits, up to five seconds, until the child of login id on this machine is reaped, so nothing writes the account's files after
// it, and says whether it was; a login on another machine, or whose child never started, is settled at once.
func (m *Manager) Settle(id string) bool {
	m.mu.Lock()
	r := m.byID[id]
	started := r != nil && r.node == "" && r.pid > 0
	m.mu.Unlock()
	if !started {
		return true
	}
	select {
	case <-r.ended:
		return true
	case <-time.After(5 * time.Second):
		return false
	}
}

// Close kills every login still running: a daemon restart ends the children it started.
func (m *Manager) Close() {
	m.mu.Lock()
	m.closing = true
	var live, started []*run
	for _, r := range m.byID {
		if r.active() {
			live = append(live, r)
		}
		if r.pid > 0 {
			started = append(started, r)
		}
	}
	m.mu.Unlock()
	for _, r := range live {
		m.end(r, Cancelled, "")
		m.kill(r)
		m.cancelThere(r)
	}
	for _, r := range started { // a killed login's exit handler still reads the account's files: wait it out
		select {
		case <-r.ended:
		case <-time.After(5 * time.Second):
		}
	}
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "login_" + hex.EncodeToString(b)
}
