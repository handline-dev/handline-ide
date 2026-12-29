package sim

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestASwipeAsksTheDriverForItsSpeedAndHoldOnlyWhenGivenAndRefusesAnOutOfRangeSpan(t *testing.T) {
	d := newDriver(t)
	e := &Env{Home: t.TempDir()}
	b := &Booted{Platform: "ios", ID: "U1", Name: "iPhone", Agent: "a1", Port: d.port()}
	if err := e.Swipe(b, "", 0, 0, 0, 100, Pace{}); err != nil {
		t.Fatal(err)
	}
	if err := e.Swipe(b, "", 0, 0, 0, 100, Pace{For: 2 * time.Second, Hold: time.Second}); err != nil {
		t.Fatal(err)
	}
	if err := e.Swipe(b, "", 0, 0, 0, 100, Pace{Hold: time.Second}); err != nil {
		t.Fatal(err)
	}
	got := d.got()
	if len(got) != 3 {
		t.Fatalf("ops %v", got)
	}
	if _, ok := got[0]["velocity"]; ok || got[0]["hold"] != nil {
		t.Errorf("a plain swipe carries %v", got[0])
	}
	if got[1]["velocity"] != 50.0 || got[1]["hold"] != 1.0 {
		t.Errorf("a 100-point drag over 2s held 1s: %v", got[1])
	}
	if _, ok := got[2]["velocity"]; ok || got[2]["hold"] != 1.0 {
		t.Errorf("a hold alone: %v", got[2])
	}
	for _, p := range []Pace{{For: -time.Second}, {Hold: 31 * time.Second}} {
		if err := e.Swipe(b, "", 0, 0, 0, 100, p); err == nil {
			t.Errorf("%+v was accepted", p)
		}
	}
	if len(d.got()) != 3 {
		t.Error("a refused span reached the driver")
	}
}

// recorder stands in for simctl's recordVideo: a shell that says it started, and writes the file once it is told to end.
func recorder(file string) func(log, name string, args ...string) (int, error) {
	return func(log, name string, args ...string) (int, error) {
		script := `echo "Recording started" > '` + log + `'; trap 'echo mp4 > '"'` + file + `'"'; exit 0' INT; while :; do sleep 0.1; done`
		cmd := exec.Command("sh", "-c", script)
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err := os.MkdirAll(filepath.Dir(log), 0o755); err != nil {
			return 0, err
		}
		if err := cmd.Start(); err != nil {
			return 0, err
		}
		go func() { _ = cmd.Wait() }()
		return cmd.Process.Pid, nil
	}
}

func recordingEnv(t *testing.T) (*Env, *Booted, string) {
	file := filepath.Join(t.TempDir(), "walk.mp4")
	var shut []string
	e := &Env{Home: t.TempDir(), Spawn: recorder(file), Run: func(name string, args ...string) ([]byte, error) {
		if c := strings.Join(args, " "); strings.HasPrefix(c, "simctl shutdown ") {
			shut = append(shut, c)
		}
		return nil, nil
	}}
	b := &Booted{Platform: "ios", ID: "U1", Name: "iPhone", Agent: "a1", Since: 1}
	if err := e.save(b); err != nil {
		t.Fatal(err)
	}
	return e, b, file
}

func TestARecordingEndsOnStopWithItsFileAndASecondStartIsRefused(t *testing.T) {
	e, b, file := recordingEnv(t)
	if err := e.Record(b, file); err != nil {
		t.Fatal(err)
	}
	if again, _ := e.Pick("a1", ""); again.Record == nil || again.Record.File != file {
		t.Fatalf("the hold does not say it records: %+v", again)
	}
	if err := e.Record(b, file); err == nil || !strings.Contains(err.Error(), "already recording") {
		t.Errorf("second start: %v", err)
	}
	got, note, err := e.StopRecord(b)
	if err != nil || got != file || note != "" {
		t.Fatalf("stop = %q %q %v", got, note, err)
	}
	if st, err := os.Stat(file); err != nil || st.Size() == 0 {
		t.Errorf("file %v %v", st, err)
	}
	if after, _ := e.Pick("a1", ""); after.Record != nil {
		t.Error("the recording is still held after stop")
	}
	if _, _, err := e.StopRecord(b); err == nil {
		t.Error("a stop with nothing recording succeeded")
	}
}

func TestARecordingStillRunningEndsWithTheDevicesHoldAndKeepsItsFile(t *testing.T) {
	e, b, file := recordingEnv(t)
	if err := e.Record(b, file); err != nil {
		t.Fatal(err)
	}
	if err := e.Shutdown(b); err != nil {
		t.Fatal(err)
	}
	if st, err := os.Stat(file); err != nil || st.Size() == 0 {
		t.Errorf("shutdown lost the file: %v %v", st, err)
	}
	if len(e.All()) != 0 {
		t.Error("the hold is still there")
	}
}

func TestARecordingThatEndedOnItsOwnIsSaidSoAtStop(t *testing.T) {
	e, b, file := recordingEnv(t)
	if err := e.Record(b, file); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(file, []byte("mp4"), 0o644)
	_ = syscall.Kill(b.Record.Pid, syscall.SIGKILL)
	if !b.Record.waitEnd(10 * time.Second) {
		t.Fatal("the stand-in did not end")
	}
	if _, note, err := e.StopRecord(b); err != nil || !strings.Contains(note, "already ended") {
		t.Errorf("note %q err %v", note, err)
	}
}

func TestAppearanceIsLightOrDark(t *testing.T) {
	var ran []string
	e := &Env{Home: t.TempDir(), Run: func(name string, args ...string) ([]byte, error) {
		ran = append(ran, strings.Join(args, " "))
		return nil, nil
	}}
	b := &Booted{Platform: "ios", ID: "U1"}
	if err := e.Appearance(b, "dark"); err != nil || ran[0] != "simctl ui U1 appearance dark" {
		t.Errorf("%v %v", ran, err)
	}
	if err := e.Appearance(b, "sepia"); err == nil {
		t.Error("sepia accepted")
	}
}
