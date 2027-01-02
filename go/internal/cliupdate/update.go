package cliupdate

import (
	"bytes"
	"context"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/agentctl/agent"
)

// Timeout is how long an update may run before it is ended; a test shortens Limit.
const Timeout = 10 * time.Minute

// Limit is the time an update is given.
var Limit = Timeout

// Run runs argv without a window and gives what it printed (both streams) and whether it ended with an error.
type Run func(ctx context.Context, argv []string) (output string, err error)

// Result is how an update ended. Failed is set for anything but a newer version read back; Reason is one short line a person can read,
// Command what to run by hand on that device (the very command the update ran, with the full path of the tool that runs it), Output its
// last lines, cleaned (Clean).
type Result struct {
	Before, After string
	Failed        bool
	Reason        string
	Command       string
	Output        string
}

// Update brings the CLI of tool at bin up to a newer version the way it was installed on this device, and says how it ended. run is how
// processes are run (nil runs them for real).
func Update(ctx context.Context, tool agent.Tool, bin, home string, run Run) Result {
	read := run
	if run == nil {
		run, read = execRun, readRun
	}
	r := Result{Before: version(ctx, bin, read)}
	source := WayOf(bin, home, tool)
	argv := source.Argv(tool)
	if len(argv) == 0 {
		r.Failed, r.Reason = true, "Installed in a way Handline does not update"
		return r
	}
	r.Command = strings.Join(argv, " ")
	ctx, cancel := context.WithTimeout(ctx, Limit)
	defer cancel()
	out, err := run(ctx, source.Run(argv))
	r.Output = Clean(out)
	r.After = version(ctx, bin, read)
	switch {
	case ctx.Err() != nil:
		r.Failed, r.Reason = true, "The update took too long"
	case Newer(r.After, r.Before):
		// a newer version read back is the only success, whatever the exit code and the text said
	case err != nil && needsPassword(out):
		r.Failed, r.Reason = true, "Needs a password"
	case err != nil:
		r.Failed, r.Reason = true, "The update command failed"
	case source.Way == Homebrew:
		r.Failed, r.Reason = true, "Homebrew did not update it"
	default:
		r.Failed, r.Reason = true, "There is no newer version"
	}
	return r
}

var versionNumber = regexp.MustCompile(`\d+(?:\.\d+)+`)

// version is the version bin prints for --version, "" when it prints none.
func version(ctx context.Context, bin string, run Run) string {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, _ := run(ctx, []string{bin, "--version"})
	return versionNumber.FindString(out)
}

// Newer is whether version a is above version b, compared number by number; false when either is missing.
func Newer(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	as, bs := strings.Split(a, "."), strings.Split(b, ".")
	for i := 0; i < max(len(as), len(bs)); i++ {
		x, y := part(as, i), part(bs, i)
		if x != y {
			return x > y
		}
	}
	return false
}

func part(parts []string, i int) int {
	if i >= len(parts) {
		return 0
	}
	n, _ := strconv.Atoi(parts[i])
	return n
}

func needsPassword(out string) bool {
	low := strings.ToLower(out)
	return strings.Contains(low, "password") || strings.Contains(low, "sudo:")
}

// execRun runs argv in a process group of its own, which the limit ends whole, with its output in a file and not a pipe: the daemon may stop
// while brew or npm runs, and a pipe that closed under them would end them half way. What a daemon that stopped leaves running finishes. The
// file loses its name as soon as it is made, so a process that exits mid-run, running no defer, leaves nothing behind; only a kill between
// the two leaves it.
func execRun(ctx context.Context, argv []string) (string, error) {
	file, err := os.CreateTemp("", "handline-update-*.log")
	if err != nil {
		return "", err
	}
	defer file.Close()
	if err := os.Remove(file.Name()); err != nil {
		return "", err
	}
	runErr := command(ctx, argv, file).Run()
	// read by position: a child still running shares the offset it writes at
	out, _ := io.ReadAll(io.NewSectionReader(file, 0, math.MaxInt64))
	if len(out) > 64<<10 {
		out = out[len(out)-64<<10:] // only the end is kept, and is cut again by Clean
	}
	return string(out), runErr
}

// readRun runs argv as execRun does but with its output in a pipe: a version read need not outlive the daemon, and every daemon and runner
// reads versions as it starts, so one killed just then must have no file to leave behind.
func readRun(ctx context.Context, argv []string) (string, error) {
	var out bytes.Buffer
	err := command(ctx, argv, &out).Run()
	return out.String(), err
}

// command is argv in a process group of its own, which the end of ctx ends whole, writing both streams to out.
func command(ctx context.Context, argv []string, out io.Writer) *exec.Cmd {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = out, out
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 3 * time.Second
	return cmd
}

// Version is the version the CLI at bin prints for --version, "" when it prints none.
func Version(bin string) string { return version(context.Background(), bin, readRun) }

// Versions reads the version of each CLI file once for each time it was changed, so that asking at every heartbeat costs one stat.
type Versions struct {
	mu   sync.Mutex
	seen map[string]string
}

// Of is the version the CLI at bin prints, "" for none; bin must be an absolute path.
func (v *Versions) Of(bin string) string {
	stamp := bin
	if real, err := filepath.EvalSymlinks(bin); err == nil {
		if st, err := os.Stat(real); err == nil {
			stamp = real + "\x00" + st.ModTime().String()
		}
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.seen == nil {
		v.seen = map[string]string{}
	}
	version, ok := v.seen[stamp]
	if !ok {
		version = Version(bin)
		v.seen[stamp] = version
	}
	return version
}
