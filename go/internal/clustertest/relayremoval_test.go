package clustertest

import (
	"errors"
	"net"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestAnInvitedMacRemovedOverTheRelayRefusesThePagesNextHello(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	server := accounttest.Start()
	t.Cleanup(server.Close)
	cluster := Start(t, Opts{Env: []string{"HANDLINE_ACCOUNT_SERVER=" + server.URL}})
	owner := cluster.Master
	if _, err := owner.Call("signin.start", map[string]any{"code": "browser-code", "code_verifier": "verifier", "request_id": "signin-owner"}); err != nil {
		t.Fatal(err)
	}
	if _, err := owner.Call("person.rename", map[string]any{"name": "Owner", "request_id": "name-owner"}); err != nil {
		t.Fatal(err)
	}
	answer, err := owner.Call("person.invite", map[string]any{"request_id": "invite-mac"})
	if err != nil {
		t.Fatal(err)
	}
	inviteURL, _ := answer["link"].(string)
	invite, err := hlclient.ReadInvite(inviteURL)
	if err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	master, _, err := hlclient.JoinInvite(home, invite, hlclient.SignIn{Code: "browser-code", Verifier: "verifier"},
		hlclient.Joining{Kind: "mac", Name: "Member", DeviceName: "Member Mac", Node: "n-member"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hlclient.LetRelayGo(home) })
	door := memberRelayDoor(t, home, master)
	var page *websocket.Conn
	waitFor(t, "the member's page to reach the relay", func() bool {
		conn, got := memberPageHello(door, master.Token)
		if result, _ := got["result"].(map[string]any); result == nil || result["offline"] == true { // the master's, not the runner's own answer
			if conn != nil {
				_ = conn.Close()
			}
			return false
		}
		page = conn
		return true
	})
	defer page.Close()
	if _, err := owner.Call("person.remove", map[string]any{"person": answer["person"], "request_id": "remove-member"}); err != nil {
		t.Fatal(err)
	}
	_ = page.SetReadDeadline(time.Now().Add(5 * time.Second))
	for {
		if _, _, err := page.ReadMessage(); err != nil {
			var timeout net.Error
			if errors.As(err, &timeout) && timeout.Timeout() {
				t.Fatal("the member's old connection stayed open")
			}
			break
		}
	}
	expectMemberUnpaired(t, door, master.Token)
	deadline := time.Now().Add(8 * time.Second)
	for {
		if _, marked := joined.RemovedOf(home); marked {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the member's runner did not retire after the relay refused it")
		}
		time.Sleep(25 * time.Millisecond)
	}
	expectMemberUnpaired(t, door, master.Token)
}

func memberRelayDoor(t *testing.T, home string, master joined.Master) string {
	t.Helper()
	if len(master.Addrs) != 0 {
		t.Fatal("the invite kept a direct address")
	}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := listener.Addr().String()
	_ = listener.Close()
	member, err := runner.Start(runner.Config{Home: home, Master: master, Listen: addr, Log: t.Logf,
		Punch: holepunch.Settings{NoAddress: true}, Waits: runner.Waits{AskDirect: time.Hour}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(member.Close)
	return addr
}

func memberPageHello(addr, token string) (*websocket.Conn, map[string]any) {
	dialer := websocket.Dialer{HandshakeTimeout: time.Second}
	ws, response, err := dialer.Dial("ws://"+addr+"/rpc", nil)
	if response != nil && response.Body != nil {
		_ = response.Body.Close()
	}
	if err != nil {
		return nil, nil
	}
	_ = ws.SetWriteDeadline(time.Now().Add(time.Second))
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))
	var reply map[string]any
	if err := ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "hello", "params": map[string]any{
		"client": "web-pc", "protocol": rpc.Protocol, "token": token,
	}}); err != nil || ws.ReadJSON(&reply) != nil {
		_ = ws.Close()
		return nil, nil
	}
	return ws, reply
}

func expectMemberUnpaired(t *testing.T, addr, token string) {
	t.Helper()
	reconnected, rejected := memberPageHello(addr, token)
	if reconnected != nil {
		defer reconnected.Close()
	}
	failure, _ := rejected["error"].(map[string]any)
	data, _ := failure["data"].(map[string]any)
	if rejected["id"] != float64(1) || failure["code"] != float64(rpc.RefusedCode) || data["gate"] != "unpaired" {
		t.Fatalf("the member's next page hello did not receive the unpaired refusal: %v", rejected)
	}
}
