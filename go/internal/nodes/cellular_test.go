package nodes

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// The board's copy and the commits of tasks wait on cellular data and in Low Data Mode while the machine's limit is on, and go with it
// off; over the relay they wait whatever the limit says.
func TestTheCellularLimitHoldsPullsUntilItIsTurnedOffButNeverLiftsTheRelays(t *testing.T) {
	r := ownersRegistry(t)
	cellular := runner.Beat{Metered: true}
	lowData := runner.Beat{Metered: true, LowData: true}
	for _, c := range []struct {
		name  string
		beat  runner.Beat
		limit int
		door  string
		gate  string // "" for answered
		words string
	}{
		{"not marked", runner.Beat{}, 1, "10.0.0.2", "", ""},
		{"cellular data", cellular, 1, "10.0.0.2", "cellular", "on cellular data"},
		{"Low Data Mode", lowData, 1, "10.0.0.2", "cellular", "in Low Data Mode"},
		{"cellular data, limit off", cellular, 0, "10.0.0.2", "", ""},
		{"Low Data Mode, limit off", lowData, 0, "10.0.0.2", "", ""},
		{"the relay on cellular data, limit off", cellular, 0, rpc.RelayDoor, "relay", "over the relay"},
	} {
		run(t, r, "UPDATE nodes SET cellular_limit = 1 WHERE id = 'n1'")
		if c.limit == 0 {
			run(t, r, "UPDATE nodes SET cellular_limit = 0 WHERE id = 'n1'")
		}
		link := &rpc.Conn{Door: c.door}
		r.links["n1"] = link
		r.beats["n1"] = heard{at: time.Now(), beat: c.beat}
		for call, pull := range map[string]func(*rpc.Conn, map[string]any) (any, error){"copy": r.copyPull, "commits": r.workMirror} {
			_, err := pull(link, map[string]any{})
			var refused *rpc.Error
			gate := ""
			if errors.As(err, &refused) {
				gate, _ = refused.Data["gate"].(string)
			}
			if gate != c.gate || c.gate == "" && err != nil || c.gate != "" && !strings.Contains(err.Error(), c.words) {
				t.Errorf("%s, %s: %v", c.name, call, err)
			}
		}
		if _, held := r.Held("n1"); held != (c.beat.Metered && c.limit == 1) {
			t.Errorf("%s: held %v", c.name, held)
		}
	}
}
