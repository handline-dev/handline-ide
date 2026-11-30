package lifecycle

import (
	"net/url"
	"os"
	"strings"
	"testing"
)

// A session's node processes load the Electron guard, after the NODE_OPTIONS its environment already has, once; a session on a runner
// is handed none.
func TestASessionsNodeLoadsTheElectronGuardAfterItsOwnOptions(t *testing.T) {
	r := newLaunchRig(t)
	r.l.Ports.Accounts = inheritingAccounts{fakeAccounts{true}}
	site := r.site()
	site.Env = map[string]string{"NODE_OPTIONS": "--max-old-space-size=4096"}
	_, env, err := r.l.Build(site, "ann", nil, false, "main")
	if err != nil {
		t.Fatal(err)
	}
	want := "--max-old-space-size=4096 " + electronGuardOption
	if env["NODE_OPTIONS"] != want {
		t.Fatalf("NODE_OPTIONS %q, want %q", env["NODE_OPTIONS"], want)
	}
	guardElectron(env)
	if env["NODE_OPTIONS"] != want {
		t.Fatalf("added twice: %q", env["NODE_OPTIONS"])
	}
	body, ok := strings.CutPrefix(electronGuardOption, "--import=data:text/javascript,")
	if js, err := url.PathUnescape(body); !ok || err != nil || js != electronGuard || strings.ContainsAny(body, " \"'\\+") {
		t.Fatalf("the option is not the guard as one word: %q", electronGuardOption)
	}

	r.l.Ports.Devices = fakeDevices{"on": {"ann": "box"}, "box": {"main": "/r/main"}}
	far := &Site{Cwd: t.TempDir(), Env: map[string]string{}, Node: "box", Handle: "term_1", WorktreeID: "wt_1", PID: os.Getpid(), HlExe: "hl"}
	if _, farEnv, err := r.l.Build(far, "ann", nil, false, "main"); err != nil || farEnv["NODE_OPTIONS"] != "" {
		t.Fatalf("a session on a runner: %q %v", farEnv["NODE_OPTIONS"], err)
	}
}
