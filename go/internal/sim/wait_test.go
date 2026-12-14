package sim

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/peer"
)

// pixelEnv is a home whose one device is a running emulator named pixel; each device listing is sent on listed.
func pixelEnv(t *testing.T, listed chan<- struct{}) *Env {
	sdk := t.TempDir()
	if err := os.MkdirAll(filepath.Join(sdk, "platform-tools"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(sdk, "platform-tools", "adb"), nil, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("ANDROID_HOME", sdk)
	t.Setenv("ANDROID_SDK_ROOT", "")
	return &Env{Home: t.TempDir(), Run: func(name string, args ...string) ([]byte, error) {
		switch c := strings.Join(args, " "); c {
		case "devices":
			if listed != nil {
				listed <- struct{}{}
			}
			return []byte("List of devices attached\nemulator-5554\tdevice\n"), nil
		case "-s emulator-5554 emu avd name":
			return []byte("pixel\nOK"), nil
		}
		return nil, errors.New("not here")
	}}
}

func holdPixel(t *testing.T, e *Env, b Booted) {
	b.Platform, b.ID, b.Name, b.Serial, b.Since = "android", "emulator-5554", "pixel", "emulator-5554", 1
	if err := e.save(&b); err != nil {
		t.Fatal(err)
	}
}

type booted struct {
	b   *Booted
	err error
}

func TestTwoWaitersGetTheDeviceOneAtATimeAsItIsLetGo(t *testing.T) {
	listed := make(chan struct{}, 100)
	e := pixelEnv(t, listed)
	holdPixel(t, e, Booted{Agent: "holder"})
	got := make(chan booted, 2)
	for _, a := range []string{"w1", "w2"} {
		go func() {
			b, err := e.BootWait(a, "pixel", time.Minute)
			got <- booted{b, err}
		}()
	}
	<-listed
	<-listed
	select {
	case r := <-got:
		t.Fatalf("a waiter returned while the holder has the device: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
	e.forget(&Booted{Platform: "android", ID: "emulator-5554"})
	first := <-got
	if first.err != nil {
		t.Fatalf("the first waiter after the release: %v", first.err)
	}
	select {
	case r := <-got:
		t.Fatalf("both waiters got the device: %+v", r)
	case <-time.After(100 * time.Millisecond):
	}
	if held := e.All(); len(held) != 1 || held[0].Agent != first.b.Agent {
		t.Fatalf("held after the first release = %v, want %s's", held, first.b.Agent)
	}
	e.forget(first.b)
	second := <-got
	if second.err != nil || second.b.Agent == first.b.Agent {
		t.Fatalf("the second waiter = %+v, after %s", second, first.b.Agent)
	}
}

func TestAWaitPastItsSpanNamesTheHolder(t *testing.T) {
	e := pixelEnv(t, nil)
	holdPixel(t, e, Booted{Agent: "holder"})
	start := time.Now()
	_, err := e.BootWait("w", "pixel", 150*time.Millisecond)
	if err == nil || err.Error() != "pixel is in use by holder" {
		t.Errorf("a wait past its span = %v", err)
	}
	if took := time.Since(start); took < 150*time.Millisecond {
		t.Errorf("the wait gave up after %v, before its span", took)
	}
	if b, err := e.BootWait("holder", "pixel", time.Minute); err != nil || b.Agent != "holder" {
		t.Errorf("the holder booting its own device = %v, %v", b, err)
	}
}

// job starts a process standing in for a background job, and stops it.
func job(t *testing.T) (pid int, start string, stop func()) {
	cmd := exec.Command("sleep", "60")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	p, ok := peer.Lookup(cmd.Process.Pid)
	if !ok {
		t.Fatal("no start time for the job")
	}
	stopped := false
	stop = func() {
		if !stopped {
			stopped = true
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}
	t.Cleanup(stop)
	return cmd.Process.Pid, p.Start, stop
}

func TestAJobsHoldEndsWithTheJobAndAnAgentsStays(t *testing.T) {
	e := pixelEnv(t, nil)
	var mu sync.Mutex
	var calls []string
	run := e.Run
	e.Run = func(name string, args ...string) ([]byte, error) {
		mu.Lock()
		calls = append(calls, strings.Join(args, " "))
		mu.Unlock()
		return run(name, args...)
	}
	pid, start, stop := job(t)
	holdPixel(t, e, Booted{Agent: "a", Job: pid, JobStart: start})
	if _, err := e.Boot("b", "pixel"); err == nil || err.Error() != "pixel is in use by a (background)" {
		t.Errorf("booting a device a job holds = %v", err)
	}
	if b, err := e.Boot("a", "pixel"); err != nil || b.Job != pid {
		t.Errorf("the agent booting the device its job holds = %v, %v; want the job's hold as it is", b, err)
	}
	if e.Reap("a", nil); len(e.All()) != 1 {
		t.Error("reaping the agent let go of a device its running job holds")
	}
	got := make(chan booted, 1)
	go func() {
		b, err := e.BootWait("b", "pixel", time.Minute)
		got <- booted{b, err}
	}()
	time.Sleep(50 * time.Millisecond)
	stop()
	if r := <-got; r.err != nil || r.b.Agent != "b" || r.b.Job != 0 {
		t.Errorf("waiting on a job's device after the job ended = %+v", r)
	}
	mu.Lock()
	killed := slices.Contains(calls, "-s emulator-5554 emu kill")
	mu.Unlock()
	if !killed {
		t.Error("the device a job booted was not shut down when the job ended")
	}
	e.forget(&Booted{Platform: "android", ID: "emulator-5554"})
	holdPixel(t, e, Booted{Agent: "a", Job: os.Getpid(), JobStart: "not its start"})
	if len(e.All()) != 0 {
		t.Error("a hold whose job pid now runs another process is still held")
	}
	holdPixel(t, e, Booted{Agent: "a"})
	if len(e.All()) != 1 {
		t.Error("an agent's own hold was let go")
	}
}

func TestABootUnderAJobRecordsTheJob(t *testing.T) {
	e := pixelEnv(t, nil)
	pid, start, _ := job(t)
	e.Job = pid
	b, err := e.Boot("a", "pixel")
	if err != nil || b.Job != pid || b.JobStart != start || b.Holder() != "a (background)" {
		t.Fatalf("a boot under a job = %+v, %v", b, err)
	}
	if got, err := e.Pick("a", ""); err != nil || got.ID != b.ID {
		t.Errorf("the job picking its device = %v, %v", got, err)
	}
}
