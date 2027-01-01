package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// waitFile is the file's text once it holds want, failing after a few seconds.
func waitFile(t *testing.T, path, want string) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(path); strings.Contains(string(b), want) {
			return
		}
	}
	t.Fatalf("%s never held %q", path, want)
}

func TestAnAgentsDetachedJobRunsAndIsAdopted(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"whoami": `{"caller":{"kind":"agent","key":"a1"}}`, "session.adopt": `{"pid":1,"agent":"a1"}`})
	log := filepath.Join(r.root, "job.log")
	out, errs, code := r.run([]string{"HANDLINE_AGENT=a1"}, "detach", "--log", log, "--", "/bin/sh", "-c", "echo ran; echo oops >&2")
	if code != 0 || errs != "" {
		t.Fatalf("%q %q %d", out, errs, code)
	}
	waitFile(t, log, "ran\noops\n")
	got := calls()
	if len(got) != 2 || got[0]["method"] != "whoami" || got[1]["method"] != "session.adopt" {
		t.Fatalf("calls %v", got)
	}
	if pid := got[1]["params"].(map[string]any)["pid"]; strconv.Itoa(int(pid.(float64)))+"\n" != out {
		t.Fatalf("adopted %v, printed %q", pid, out)
	}
}

func TestAFoundersDetachedJobRunsAndNothingIsKept(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"whoami": `{"caller":{"kind":"person","key":"u1"}}`})
	done := filepath.Join(r.root, "done")
	if out, errs, code := r.run(nil, "detach", "--", "/bin/sh", "-c", "echo x > "+done); code != 0 || errs != "" || out == "" {
		t.Fatalf("%q %q %d", out, errs, code)
	}
	waitFile(t, done, "x")
	if got := calls(); len(got) != 1 || got[0]["method"] != "whoami" {
		t.Fatalf("calls %v", got)
	}
}

func TestNothingRunsForACallerTheDaemonCannotName(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"whoami": "error[role]:whoami is for a agent or above; this caller is anonymous"})
	done := filepath.Join(r.root, "done")
	if out, errs, code := r.run(nil, "detach", "--", "/bin/sh", "-c", "echo x > "+done); code != 1 || out != "" || !strings.Contains(errs, "nothing was started") {
		t.Fatalf("%q %q %d", out, errs, code)
	}
	time.Sleep(200 * time.Millisecond)
	if _, err := os.Stat(done); err == nil {
		t.Fatal("the job ran")
	}
	if got := calls(); len(got) != 1 {
		t.Fatalf("calls %v", got)
	}
}

func TestAJobTheDaemonDoesNotAdoptIsStopped(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"whoami": `{"caller":{"kind":"agent","key":"a1"}}`, "session.adopt": "error[state]:not a running child"})
	if out, errs, code := r.run([]string{"HANDLINE_AGENT=a1"}, "detach", "--", "sleep", "30"); code != 1 || out != "" || !strings.Contains(errs, "stopped") {
		t.Fatalf("%q %q %d", out, errs, code)
	}
	got := calls()
	pid := int(got[len(got)-1]["params"].(map[string]any)["pid"].(float64))
	if err := syscall.Kill(pid, 0); err != syscall.ESRCH {
		t.Fatalf("the job %d still runs: %v", pid, err)
	}
}

func TestDetachTakesOnlyItsForm(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{"detach"}, {"detach", "--"}, {"detach", "sleep", "1"}, {"detach", "--log"}, {"detach", "--log", "a", "--log", "b", "--", "x"},
		{"detach", "--asked", " ", "--", "x"}, {"detach", "--asked", "two\nlines", "--", "x"}} {
		if _, errs, code := r.run(nil, args...); code != 2 || !strings.Contains(errs, "usage: hl detach") {
			t.Errorf("%v: %q %d", args, errs, code)
		}
	}
}

// A job marked as asked for carries why, for itself and all it runs.
func TestDetachAskedMarksTheJob(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"whoami": `{"caller":{"kind":"person"}}`})
	out := filepath.Join(t.TempDir(), "job.log")
	if _, errs, code := r.run(nil, "detach", "--log", out, "--asked", "a preview to open", "--", "sh", "-c", `echo "$HANDLINE_ASKED"`); code != 0 {
		t.Fatalf("%q %d", errs, code)
	}
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if b, _ := os.ReadFile(out); string(b) == "a preview to open\n" {
			return
		}
	}
	t.Error("the job did not carry its mark")
}
