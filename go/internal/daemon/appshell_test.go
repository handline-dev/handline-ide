package daemon

import "testing"

// The app's refusals name its machine: an Update or a channel pick is pressed from any machine of the cluster.
func TestTheAppsRefusalsNameItsMachine(t *testing.T) {
	t.Parallel()
	a := &appShell{machine: func() string { return "Studio" }}
	if err := a.setChannel("nightly"); err == nil || err.Error() != "refused: the Mac app is not open on Studio" {
		t.Fatalf("channel: %v", err)
	}
	if err := a.update("1.2.0"); err == nil || err.Error() != "refused: the Mac app is not open on Studio" {
		t.Fatalf("update: %v", err)
	}
}
