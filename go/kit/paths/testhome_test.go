package paths

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// A test binary started with HANDLINE_HOME at the live home never resolves it: the binary is run again with it set, and its Home is
// another folder, with the variable gone for anything it starts. A scratch home it inherits stays.
func TestATestBinaryDropsAnInheritedLiveHome(t *testing.T) {
	if os.Getenv("HL_PATHS_CHILD") == "1" {
		v, set := os.LookupEnv("HANDLINE_HOME")
		os.Stdout.WriteString("home=" + Home() + "\nset=" + map[bool]string{true: v, false: "<unset>"}[set] + "\n")
		return
	}
	live := filepath.Join(RealUserHome(), ".handline")
	scratch := t.TempDir()
	for _, tc := range []struct{ inherited, home, set string }{
		{live, "", "<unset>"},
		{scratch, scratch, scratch},
	} {
		cmd := exec.Command(os.Args[0], "-test.run=^TestATestBinaryDropsAnInheritedLiveHome$")
		cmd.Env = append(os.Environ(), "HL_PATHS_CHILD=1", "HANDLINE_HOME="+tc.inherited)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%v: %s", err, out)
		}
		home, set := between(string(out), "home=", "\n"), between(string(out), "set=", "\n")
		if IsLive(home) || (tc.home != "" && home != tc.home) || set != tc.set {
			t.Fatalf("inherited %s: home %q, set %q", tc.inherited, home, set)
		}
	}
}

// A test binary started from an agent's shell never sees the folders of that agent's logins.
func TestATestBinaryDropsInheritedToolFolders(t *testing.T) {
	if os.Getenv("HL_PATHS_CHILD") == "folders" {
		for _, name := range toolFolderVars {
			if v, ok := os.LookupEnv(name); ok {
				t.Errorf("%s = %q was kept", name, v)
			}
		}
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestATestBinaryDropsInheritedToolFolders$")
	cmd.Env = append(os.Environ(), "HL_PATHS_CHILD=folders")
	for _, name := range toolFolderVars {
		cmd.Env = append(cmd.Env, name+"="+t.TempDir())
	}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
}

func between(s, from, to string) string {
	_, rest, _ := strings.Cut(s, from)
	v, _, _ := strings.Cut(rest, to)
	return v
}

func TestATestBinaryHandsItsStandInUserHomeToWhatItStarts(t *testing.T) {
	if os.Getenv("HL_PATHS_CHILD") == "root" {
		os.Stdout.WriteString("root=" + os.Getenv("HANDLINE_TEST_ROOT") + "\n")
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestATestBinaryHandsItsStandInUserHomeToWhatItStarts$")
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "HANDLINE_TEST_ROOT=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	cmd.Env = append(cmd.Env, "HL_PATHS_CHILD=root")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	if got, want := between(string(out), "root=", "\n"), filepath.Join(filepath.Dir(os.Args[0]), "user-home"); got != want {
		t.Fatalf("HANDLINE_TEST_ROOT = %q, want the stand-in %q", got, want)
	}
}
