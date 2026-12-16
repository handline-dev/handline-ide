package macask

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// logStream runs log stream, held (held), on macOS; elsewhere it waits for ctx.
func logStream(ctx context.Context) (io.ReadCloser, func() error, error) {
	if runtime.GOOS != "darwin" {
		<-ctx.Done()
		return nil, nil, ctx.Err()
	}
	return held(ctx, "/usr/bin/log", "stream", "--style", "ndjson", "--predicate", Predicate)
}

// held runs argv under a shell that ends it once this process's end of its stdin closes, on ctx's end and a killed daemon's too:
// log stream outlives its parent. The shell gives a job it starts in the background /dev/null for stdin, so the job that waits reads
// a copy made before (fd 3); it holds neither output, so a command that ends on its own ends the read.
func held(ctx context.Context, argv ...string) (io.ReadCloser, func() error, error) {
	cmd := exec.CommandContext(ctx, "/bin/sh", append([]string{"-c", `exec 3<&0; "$@" 3<&- & c=$!; (read _ <&3; kill $c) >/dev/null 2>&1 & wait $c`,
		"sh"}, argv...)...)
	hold, err := cmd.StdinPipe()
	if err != nil {
		return nil, nil, err
	}
	cmd.Cancel = hold.Close // a kill would leave the command running: the shell ends it when its stdin closes
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, nil, err
	}
	var errs bytes.Buffer
	cmd.Stderr = &errs
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	wait := func() error {
		_ = hold.Close() // a read that stopped early (a line too long) ends the command too
		err := cmd.Wait()
		if msg := strings.TrimSpace(errs.String()); msg != "" {
			err = errors.New(firstLine(msg))
		}
		return err
	}
	return out, wait, nil
}

func firstLine(s string) string {
	l, _, _ := strings.Cut(s, "\n")
	return l
}

// windowsScript counts the windows UserNotificationCenter shows that are big enough to be one that asks (it keeps a 4x4 one beside).
const windowsScript = `ObjC.import('CoreGraphics');
var l = ObjC.deepUnwrap(ObjC.castRefToObject($.CGWindowListCopyWindowInfo(1, 0)));
String(l.filter(function(w){return w.kCGWindowOwnerName==='UserNotificationCenter' && w.kCGWindowBounds.Width>=100 && w.kCGWindowBounds.Height>=100}).length)`

// probeTimeout bounds one ps or window list run, so a hung one does not stop the watcher.
const probeTimeout = 10 * time.Second

// Windows is how many permission windows are up on this machine: the window list needs no grant.
func Windows() (int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), probeTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, "osascript", "-l", "JavaScript", "-e", windowsScript).Output()
	if err != nil {
		return 0, err
	}
	var n int
	if err := json.Unmarshal(bytes.TrimSpace(out), &n); err != nil {
		return 0, err
	}
	return n, nil
}
