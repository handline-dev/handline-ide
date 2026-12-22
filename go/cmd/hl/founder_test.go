package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/protected"
)

// founderRig is a rig whose terminal holds the founder key.
func founderRig(t *testing.T) *rig {
	r := newRig(t)
	t.Setenv("HANDLINE_TEST_ROOT", r.root)
	dir := filepath.Join(protected.RootFor(r.home), "founder-keys")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "key"), []byte("k\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return r
}

// device pair makes a code through the daemon; listing and revoking are the app's, so they are not understood here.
func TestDevicePairGoesThroughTheDaemonAndNothingElseIsADeviceVerb(t *testing.T) {
	r := founderRig(t)
	calls := r.daemon(map[string]string{
		"device.pair": `{"code":"123456","expires_at":"2026-10-17T10:05:00Z","web_link":"http://mac.tail1.ts.net:7443/#pair=123456","fingerprint":""}`,
	})
	out, _, code := r.run(nil, "device", "pair", "--name", "watch")
	if code != 0 || out != "code: 123456   (one time, expires 2026-10-17T10:05:00Z)\nlink: http://mac.tail1.ts.net:7443/#pair=123456\n" {
		t.Errorf("pair: %q %d", out, code)
	}
	for _, args := range [][]string{{"device", "list"}, {"device", "revoke", "dev_1"}, {"device", "pair", "--host", "1.2.3.4"}} {
		if _, _, code := r.run(nil, args...); code != 2 {
			t.Errorf("%v: %d", args, code)
		}
	}
	if got := sent(calls()); !reflect.DeepEqual(got, []string{`device.pair {"name":"watch"}`}) {
		t.Fatalf("calls %v", got)
	}
}

// A daemon with no listener refuses, and the refusal is shown as it is.
func TestDevicePairShowsTheDaemonsRefusal(t *testing.T) {
	r := founderRig(t)
	r.daemon(map[string]string{"device.pair": "error:the network listener is off"})
	_, errs, code := r.run(nil, "device", "pair")
	if code != 1 || !strings.Contains(errs, "the network listener is off") || strings.Contains(errs, "gateway") {
		t.Fatalf("%q %d", errs, code)
	}
}

func TestNonInteractiveInviteNeedsBrowserCode(t *testing.T) {
	r := founderRig(t)
	out, errs, code := r.run(nil, "device", "join", "https://example.test/join/test", "--sign-in-only", "--non-interactive")
	if code != 1 || out != "" || errs != "sign-in refused: Sign in first\n" {
		t.Fatalf("join: stdout %q, stderr %q, exit %d", out, errs, code)
	}
}

// device rename sends the device and its new name, and shows a refusal as it is.
func TestDeviceRenameGoesThroughTheDaemon(t *testing.T) {
	r := founderRig(t)
	calls := r.daemon(map[string]string{"device.rename": `{"accepted":true}`})
	if out, _, code := r.run(nil, "device", "rename", "dev_1", "Studio Mac"); code != 0 || out != "renamed: dev_1 is Studio Mac\n" {
		t.Errorf("rename: %q %d", out, code)
	}
	if got := sent(calls()); !reflect.DeepEqual(got, []string{`device.rename {"device":"dev_1","name":"Studio Mac"}`}) {
		t.Fatalf("calls %v", got)
	}
	r.daemon(map[string]string{"device.rename": "error:Another device is called Studio Mac"})
	if _, errs, code := r.run(nil, "device", "rename", "dev_2", "Studio Mac"); code != 1 || !strings.Contains(errs, "Another device is called Studio Mac") {
		t.Fatalf("%q %d", errs, code)
	}
}
