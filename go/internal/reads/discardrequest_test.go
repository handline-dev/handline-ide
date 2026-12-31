package reads

import (
	"bufio"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type discardOwnerAuth struct{}

func (discardOwnerAuth) AgentOf(int) string           { return "" }
func (discardOwnerAuth) FounderKeyOK(key string) bool { return key == "founder" }
func (discardOwnerAuth) SessionsReadable() error      { return nil }

func TestDiscardedRequestMovesFromProgressToEnded(t *testing.T) {
	e := testEnv(t)
	addAgent(t, e, "worker", "")
	worker := teamtest.Key(t, e.Home, "worker")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, request) VALUES(1, 'request', ?, 'p1', 1, 'p1', 1), (2, 'work', ?, 'p1', 1, 'p1', 1)", worker, worker)
	if view := requestsViewOf(t, e, nil); len(view["in_progress"].([]map[string]any)) != 1 {
		t.Fatalf("request was not in progress: %v", view)
	}
	server := rpc.NewServer(discardOwnerAuth{}, "x", store.LatestVersion(), "local", func(string, ...any) {})
	server.DB, server.Names = e.DB, teamtest.DB(t, e.Home)
	taskwrites.Register(server, e.Home, nil, nil, nil)
	client, peer := net.Pipe()
	done := make(chan struct{})
	go func() { server.Serve(rpc.NewLineTransport(peer), 0); peer.Close(); close(done) }()
	defer func() { client.Close(); <-done }()
	_ = client.SetDeadline(time.Now().Add(10 * time.Second))
	reader := bufio.NewReader(client)
	for _, line := range []string{
		`{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"task.discard","params":{"task":1,"confirm_request_work":true,"request_id":"discard"}}`,
	} {
		if _, err := client.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		response, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var reply map[string]any
		if err := json.Unmarshal(response, &reply); err != nil || reply["error"] != nil {
			t.Fatalf("%s: %v", response, err)
		}
	}
	view := requestsViewOf(t, e, nil)
	decided := view["decided"].([]map[string]any)
	if len(view["in_progress"].([]map[string]any)) != 0 || len(decided) != 1 || decided[0]["request"].(map[string]any)["state"] != "discarded" {
		t.Fatalf("the person's discard should be seen in decided, not in progress: %v", view)
	}
}
