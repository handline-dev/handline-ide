package session

import "testing"

func TestBootsSimulator(t *testing.T) {
	for cmd, want := range map[string]bool{
		"xcrun simctl boot 'iPhone 16'":  true,
		"cd /w && open -a Simulator":     true,
		"cd go && go test ./x":           false,
		"tools/check.sh 2>&1 | tail -20": false,
	} {
		if got := BootsSimulator(cmd); got != want {
			t.Errorf("%q: %v, want %v", cmd, got, want)
		}
	}
}
