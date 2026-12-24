package sessionrpc

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
)

func TestStopServerAnswersByWhatTheMachineSays(t *testing.T) {
	var asked struct {
		agent string
		port  int
	}
	var refreshed string
	var result error
	r := newRig(t)
	e := r.e
	e.RefreshView = func(a string) { refreshed = a }
	e.StopServer = func(agent string, port int) (int, error) { asked.agent, asked.port = agent, port; return 1, result }
	params := func(port any) map[string]any { return map[string]any{"agent": r.ann, "port": port} }
	if _, err := e.stopServer(nil, params(json.Number("0"))); err == nil {
		t.Fatal("port 0 was taken")
	}
	if _, err := e.stopServer(nil, params(json.Number("5173"))); err != nil || asked.port != 5173 || refreshed == "" {
		t.Fatalf("asked %+v refreshed %q err %v", asked, refreshed, err)
	}
	result = procload.ErrNoServer
	var refusal *rpc.Error
	if _, err := e.stopServer(nil, params(json.Number("5173"))); !errors.As(err, &refusal) || refusal.Code != "not_found" {
		t.Fatalf("no server: %v", err)
	}
	result = ErrServerMachineOffline
	if _, err := e.stopServer(nil, params(json.Number("5173"))); err == nil || errors.Is(err, procload.ErrNoServer) {
		t.Fatalf("offline: %v", err)
	}
}
