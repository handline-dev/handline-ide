package main

import (
	"strings"
	"testing"
)

// hl github connect prints the device page and code, sends the machine asked for, and waits for the login's end.
func TestGitHubConnectPrintsTheCodeAndTheAccount(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{
		"github.connect": `{"accepted":true,"login_id":"g1","state":"waiting","url":"https://github.com/login/device","device_code":"ABCD-1234"}`,
		"github.list":    `{"connections":[],"login":{"login_id":"g1","state":"done","account":"kim-gh","machine":"n-box"}}`,
	})
	out, errs, code := r.run(nil, "github", "connect", "--machine", "n-box")
	if code != 0 || out != "Open https://github.com/login/device and type the code ABCD-1234\nconnected as kim-gh\n" {
		t.Fatalf("exit %d, out %q, err %q", code, out, errs)
	}
	if got := sent(calls()); len(got) < 1 || !strings.Contains(got[0], `"machine":"n-box"`) {
		t.Fatalf("sent %v", got)
	}
}
