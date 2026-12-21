package runner

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/handline/handline/go/internal/lentrun"
	"github.com/handline/handline/go/protocol/rpc"
)

// A command a session on the main computer runs here (hl use, placed on this Mac): the main computer sends what the project's scratch
// clone lacks (runner.lent.have, runner.lent.put), then runner.lent.run checks out the commit, prepares the repo, runs the command with
// its output going up as runner.output notices, and ends with one naming its exit and how many files it changed; runner.lent.patch
// hands those changes over.

// lentRuns is the commands run here for the main computer, by stream, and one lock a project, so two runs never share its clone.
type lentRuns struct {
	mu     sync.Mutex
	runs   map[string]*context.CancelFunc // by stream; the pointer tells a run from a later one under the same id
	locks  map[string]*sync.Mutex
	pathOf func() string // a test's stand-in for loginPath
}

// lentPiece is the most output one notice carries, well under the link's message limit once encoded.
const lentPiece = 256 << 10

// installs is how a repo's packages are installed from its lockfile, by the file at its top: the first one present is used.
var installs = []struct {
	lock string
	argv []string
}{
	{"pnpm-lock.yaml", []string{"pnpm", "install", "--frozen-lockfile"}},
	{"package-lock.json", []string{"npm", "ci"}},
	{"yarn.lock", []string{"yarn", "install", "--frozen-lockfile"}},
	{"bun.lock", []string{"bun", "install", "--frozen-lockfile"}},
	{"bun.lockb", []string{"bun", "install", "--frozen-lockfile"}},
}

// installedFile keeps, in a clone's git folder, the lockfile blob its packages were last installed from.
const installedFile = "handline-installed"

func (r *Runner) lentClone(p map[string]any) (string, error) {
	project, _ := p["project"].(string)
	if project == "" || strings.ContainsAny(project, `/\.`) {
		return "", rpc.BadRequestError("project is a key", "project", rpc.InvalidParams)
	}
	return filepath.Join(r.cfg.Home, "lent", project), nil
}

// lentHave is runner.lent.have: the commits the project's clone holds named, made empty if it is new.
func (r *Runner) lentHave(p map[string]any) (any, error) {
	dir, err := r.lentClone(p)
	if err != nil {
		return nil, err
	}
	lock := r.lent.lock(dir)
	lock.Lock()
	defer lock.Unlock()
	if err := lentrun.Clone(dir); err != nil {
		return nil, err
	}
	have, err := lentrun.Have(dir)
	if err != nil {
		return nil, err
	}
	return map[string]any{"have": have}, nil
}

// lentPut is runner.lent.put: one piece of send's bundle, in order; the last one takes the bundle into the clone.
func (r *Runner) lentPut(p map[string]any) (any, error) {
	dir, err := r.lentClone(p)
	if err != nil {
		return nil, err
	}
	send, _ := p["send"].(string)
	data, derr := base64.StdEncoding.DecodeString(fmt.Sprint(p["data"]))
	if send == "" || strings.ContainsAny(send, `/\.`) || derr != nil {
		return nil, rpc.BadRequestError("send is a key and data base64", "data", rpc.InvalidParams)
	}
	file := filepath.Join(dir, ".git", "handline-"+send+".bundle")
	flags := os.O_WRONLY | os.O_CREATE | os.O_APPEND
	if first, _ := p["first"].(bool); first {
		flags |= os.O_TRUNC
	}
	f, err := os.OpenFile(file, flags, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(data)
	if err = errors.Join(err, f.Close()); err != nil {
		return nil, err
	}
	if last, _ := p["last"].(bool); last {
		lock := r.lent.lock(dir)
		lock.Lock()
		err = lentrun.Fetch(dir, file)
		lock.Unlock()
		os.Remove(file)
		if err != nil {
			return nil, err
		}
	}
	return map[string]any{"accepted": true}, nil
}

// lentPatch is runner.lent.patch: up to CopyChunk bytes of a run's changes from offset; the file goes once read to its end.
func (r *Runner) lentPatch(p map[string]any) (any, error) {
	dir, err := r.lentClone(p)
	if err != nil {
		return nil, err
	}
	stream, _ := p["stream"].(string)
	off, _ := rpc.AsInt(p["offset"])
	if stream == "" || strings.ContainsAny(stream, `/\.`) || off < 0 {
		return nil, rpc.BadRequestError("stream is a key and offset a whole number", "stream", rpc.InvalidParams)
	}
	file := patchFile(dir, stream)
	f, err := os.Open(file)
	if err != nil {
		return nil, rpc.NotFoundError("no changes of run " + stream + " here")
	}
	defer f.Close()
	buf := make([]byte, lentPiece)
	n, err := f.ReadAt(buf, off)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil, err
	}
	eof := errors.Is(err, io.EOF)
	if eof {
		os.Remove(file)
	}
	return map[string]any{"data": buf[:n], "eof": eof}, nil
}

func patchFile(clone, stream string) string {
	return filepath.Join(clone, ".git", "handline-"+stream+".patch")
}

// lentRun is runner.lent.run: it starts the run and answers; what the run says, and its end, go up with notify.
// on is the link it was asked on: a run asked on a link that has ended since is refused, since that link's stop has passed it by (nil
// in a test, which has no link).
func (r *Runner) lentRun(p map[string]any, notify func(string, map[string]any) bool, on *rpc.Link) (any, error) {
	clone, err := r.lentClone(p)
	if err != nil {
		return nil, err
	}
	stream, _ := p["stream"].(string)
	commit, _ := p["commit"].(string)
	rel, _ := p["dir"].(string)
	argv, err := stringList(p, "argv")
	wd := filepath.Join(clone, rel)
	if err != nil || len(argv) == 0 || stream == "" || commit == "" || (wd != clone && !strings.HasPrefix(wd, clone+string(filepath.Separator))) {
		return nil, rpc.BadRequestError("a run is a stream, a commit, a dir under its clone and an argv", "argv", rpc.InvalidParams)
	}
	ask := lentAskOf(p)
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock() // Close waits on wg once stopped is set: none is added after; a link's end stops what was started on it before
	if r.stopped || (on != nil && r.link != on) {
		r.mu.Unlock()
		cancel()
		return nil, rpc.Refused("the runner is stopping, or the link this was asked on has ended", "state", "")
	}
	r.wg.Add(1)
	run := &cancel
	lock := r.lent.start(stream, clone, run)
	r.mu.Unlock()
	go func() {
		defer r.wg.Done()
		defer r.lent.end(stream, run)
		lock.Lock()
		defer lock.Unlock()
		if ctx.Err() != nil {
			notify("runner.output", map[string]any{"stream": stream, "end": true, "stopped": true, "exit": -1})
			return
		}
		end := r.lentWork(ctx, clone, wd, commit, stream, argv, ask, func(fd int, b []byte) {
			notify("runner.output", map[string]any{"stream": stream, "fd": fd, "data": b})
		})
		if err := lentrun.Prune(clone); err != nil && r.cfg.Log != nil {
			r.cfg.Log("lent run: could not reclaim space in %s: %v", clone, err)
		}
		end["stream"], end["end"] = stream, true
		notify("runner.output", end)
	}()
	return map[string]any{"accepted": true}, nil
}

func (l *lentRuns) start(stream, clone string, run *context.CancelFunc) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs == nil {
		l.runs = map[string]*context.CancelFunc{}
	}
	l.runs[stream] = run
	return l.lockLocked(clone)
}

// lock is clone's lock: one run, and one write of its git, at a time.
func (l *lentRuns) lock(clone string) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.lockLocked(clone)
}

func (l *lentRuns) lockLocked(clone string) *sync.Mutex {
	if l.locks == nil {
		l.locks = map[string]*sync.Mutex{}
	}
	if l.locks[clone] == nil {
		l.locks[clone] = &sync.Mutex{}
	}
	return l.locks[clone]
}

func (l *lentRuns) end(stream string, run *context.CancelFunc) {
	(*run)()
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.runs[stream] == run {
		delete(l.runs, stream)
	}
}

// stop ends the run of stream, or with "" every run: the main computer stopped asking, or its link is gone.
func (l *lentRuns) stop(stream string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for s, cancel := range l.runs {
		if stream == "" || s == stream {
			(*cancel)()
		}
	}
}

// lentWork checks the commit out and names its base, installs the repo's packages when its lockfile changed, runs argv in wd and writes what it changed:
// the end notice's fields. A tool missing here ends with home, the reason the run goes back to the main computer.
func (r *Runner) lentWork(ctx context.Context, clone, wd, commit, stream string, argv []string, ask lentAsk, say func(int, []byte),
) map[string]any {
	if err := lentrun.Checkout(clone, commit); err != nil {
		return map[string]any{"home": "its commit could not be checked out: " + err.Error()}
	}
	if err := lentrun.SetBase(clone, ask.base); err != nil {
		return map[string]any{"home": "its base branches could not be named: " + err.Error()}
	}
	path := loginPath
	if r.lent.pathOf != nil {
		path = r.lent.pathOf
	}
	env := ask.env(runEnv(path()))
	if _, err := lookPath(argv[0], wd, env); err != nil {
		return map[string]any{"home": "there is no " + argv[0]}
	}
	if why, out, code := prepare(ctx, clone, commit, env); why != "" {
		return map[string]any{"home": why}
	} else if code != 0 {
		say(2, out)
		return map[string]any{"exit": code}
	}
	before, err := lentrun.Mark(clone)
	if err != nil {
		return map[string]any{"home": err.Error()}
	}
	code := execute(ctx, argv, wd, env, chunks{1, say}, chunks{2, say})
	if ctx.Err() != nil {
		return map[string]any{"exit": code, "stopped": true}
	}
	if code == 127 { // the shell's answer for a command it could not find
		return map[string]any{"home": argv[0] + " ran a command that is not there (exit 127)"}
	}
	files, err := lentrun.Changes(clone, before, patchFile(clone, stream))
	if err != nil {
		return map[string]any{"exit": code, "changes": err.Error()}
	}
	return map[string]any{"exit": code, "files": files}
}

// prepare installs the clone's packages when its lockfile differs from the one they were last installed from: why the run goes home
// (its installer is not here), else what the install printed and its exit.
func prepare(ctx context.Context, clone, commit string, env []string) (string, []byte, int) {
	for _, in := range installs {
		blob := lentrun.Blob(clone, commit, in.lock)
		if blob == "" {
			continue
		}
		stamp := filepath.Join(clone, ".git", installedFile)
		if b, _ := os.ReadFile(stamp); string(b) == blob {
			return "", nil, 0
		}
		if _, err := lookPath(in.argv[0], clone, env); err != nil {
			return "there is no " + in.argv[0] + " to install from " + in.lock, nil, 0
		}
		var out bytes.Buffer
		if code := execute(ctx, in.argv, clone, env, &out, &out); code != 0 {
			return "", append([]byte(strings.Join(in.argv, " ")+" failed:\n"), out.Bytes()...), code
		}
		_ = os.WriteFile(stamp, []byte(blob), 0o600) // one not written installs again next time
		return "", nil, 0
	}
	return "", nil, 0
}

// chunks passes what a command writes to say, in pieces a notice can carry.
type chunks struct {
	fd  int
	say func(int, []byte)
}

func (c chunks) Write(p []byte) (int, error) {
	for i := 0; i < len(p); i += lentPiece {
		c.say(c.fd, bytes.Clone(p[i:min(i+lentPiece, len(p))]))
	}
	return len(p), nil
}

// execute runs argv in dir with env, its output to stdout and stderr, and is its exit code: 128 plus the signal for one a signal ended,
// -1 for one that could not start. The whole process group goes when ctx ends.
func execute(ctx context.Context, argv []string, dir string, env []string, stdout, stderr io.Writer) int {
	path, err := lookPath(argv[0], dir, env)
	if err != nil {
		return 127
	}
	cmd := exec.CommandContext(ctx, path, argv[1:]...)
	cmd.Args[0] = argv[0]
	cmd.Dir, cmd.Env, cmd.Stdout, cmd.Stderr = dir, env, stdout, stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = 5 * time.Second
	_ = cmd.Run()
	if cmd.ProcessState == nil { // it ran when there is a state, even if a child it left kept its output open past WaitDelay
		return -1
	}
	if st, ok := cmd.ProcessState.Sys().(syscall.WaitStatus); ok && st.Signaled() {
		return 128 + int(st.Signal())
	}
	return cmd.ProcessState.ExitCode()
}

// lookPath is where name runs from in dir with env's PATH: a name with a slash is a path from dir.
func lookPath(name, dir string, env []string) (string, error) {
	if strings.Contains(name, "/") {
		p := name
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if st, err := os.Stat(p); err != nil || st.IsDir() || st.Mode()&0o111 == 0 {
			return "", fmt.Errorf("%s is not a program", name)
		}
		return p, nil
	}
	for _, e := range env {
		if paths, ok := strings.CutPrefix(e, "PATH="); ok {
			for _, d := range filepath.SplitList(paths) {
				p := filepath.Join(d, name)
				if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
					return p, nil
				}
			}
		}
	}
	return "", exec.ErrNotFound
}

// runEnv is this daemon's environment with path as PATH and none of Handline's own variables, which name this runner's home.
func runEnv(path string) []string {
	out := []string{"PATH=" + path}
	for _, e := range os.Environ() {
		if !strings.HasPrefix(e, "HANDLINE_") && !strings.HasPrefix(e, "PATH=") {
			out = append(out, e)
		}
	}
	return out
}

// loginPath is the PATH a login shell of this Mac's user has, where Homebrew and version managers put the tools: the daemon's own
// is the bare one launchd gives an app. Asked at each run, so a tool installed since is found.
func loginPath() string {
	sh := os.Getenv("SHELL")
	if sh == "" {
		sh = "/bin/zsh"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, sh, "-l", "-c", `printf '\n%s' "$PATH"`).Output()
	lines := strings.Split(string(out), "\n")
	if last := lines[len(lines)-1]; err == nil && last != "" {
		return last
	}
	return os.Getenv("PATH")
}
