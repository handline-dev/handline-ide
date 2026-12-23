package daemon

import (
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

func TestAQuietMinuteLogsNoCalls(t *testing.T) {
	t.Parallel()
	if _, ok := tallyLine([]rpc.TallyLine{{Method: "tasks.list", Client: "app", N: 3, Took: tallyQuiet - time.Millisecond}}); ok {
		t.Fatal("a minute under tallyQuiet is logged")
	}
	if l, ok := tallyLine([]rpc.TallyLine{{Method: "tasks.list", Client: "app", N: 3, Took: tallyQuiet}}); !ok || l != "3 calls 1.0s: tasks.list app 3 1.0s" {
		t.Fatalf("%q %v", l, ok)
	}
}
