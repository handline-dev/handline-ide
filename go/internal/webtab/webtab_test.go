package webtab

import (
	"bufio"
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// token is a made-up page token: 32 bytes in hex.
var token = strings.Repeat("0a", 32)

type auth struct{ agent string }

func (a auth) AgentOf(int) string         { return a.agent }
func (a auth) FounderKeyOK(k string) bool { return a.agent == "" && k == "founder" }
func (a auth) SessionsReadable() error    { return nil }

// open serves one connection as the founder ("" agent) or an agent, and is its call and its hang-up.
func open(t *testing.T, tabs *Tabs, d *sql.DB, logged *strings.Builder, agent string) (call func(method, params string) map[string]any, hangUp func()) {
	var mu sync.Mutex
	s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(f string, a ...any) {
		mu.Lock()
		fmt.Fprintf(logged, f+"\n", a...)
		mu.Unlock()
	})
	s.DB = d
	tabs.Register(s)
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { s.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	rd := bufio.NewReader(cl)
	n := 1
	call = func(method, params string) map[string]any {
		n++
		cl.SetDeadline(time.Now().Add(10 * time.Second))
		line := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":{%s}}`, n, method, params)
		if _, err := cl.Write([]byte(line + "\n")); err != nil {
			t.Fatal(err)
		}
		b, err := rd.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatalf("reply %s: %v", b, err)
		}
		return m
	}
	n--
	key := "founder"
	if agent != "" {
		key = "agent"
	}
	call("hello", `"client":"t","protocol":1,"key":"`+key+`"`)
	return call, func() { cl.Close(); <-done }
}

func errText(m map[string]any) string {
	e, _ := m["error"].(map[string]any)
	s, _ := e["message"].(string)
	return s
}

func TestTheAppTellsItsTabsAndTheyGoWithItsConnection(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker")
	tabs := New()
	var logged strings.Builder
	call, hangUp := open(t, tabs, d, &logged, "")
	endpoint := "http://127.0.0.1:4100/" + token
	set := func(tab, endpoint, rid string) map[string]any {
		return call("webtab.set", fmt.Sprintf(`"tab":%q,"url":"https://example.com/","title":"Example","endpoint":%q,"request_id":%q`, tab, endpoint, rid))
	}
	if got := set("t1", endpoint, "r1"); errText(got) != "" {
		t.Fatalf("set: %v", got)
	}
	set("t2", endpoint, "r2")
	if got := call("webtab.drop", `"tab":"t2","request_id":"r3"`); errText(got) != "" {
		t.Fatalf("drop: %v", got)
	}
	for _, bad := range []string{"http://192.168.1.2:4100/" + token, "https://127.0.0.1:4100/" + token, "http://127.0.0.1/" + token,
		"http://127.0.0.1:4100/" + token + "?x=1", "http://127.0.0.1:4100/short", "http://u@127.0.0.1:4100/" + token, "http://127.0.0.1:0/" + token, "http://127.0.0.1:99999/" + token,
		"http://127.0.0.1:4100/" + token + "?", "http://127.0.0.1:4100/" + token + "#", "http://127.0.0.1:4100/%30" + token[1:]} {
		got := set("t3", bad, "r-"+bad)
		raw, _ := json.Marshal(got)
		if !strings.Contains(errText(got), "endpoint is http://127.0.0.1:<port>/<token>") || strings.Contains(string(raw), token[8:]) {
			t.Errorf("%s: %v", bad, got)
		}
	}
	list := tabs.List()
	if len(list) != 1 || list[0].ID != "t1" || list[0].URL != "https://example.com/" || list[0].Title != "Example" || list[0].endpoint != endpoint {
		t.Fatalf("tabs: %+v", list)
	}
	// A retry with the same request id is carried out again, not answered from a kept reply: nothing of the call is kept.
	if got := set("t1", endpoint, "r1"); errText(got) != "" || got["result"].(map[string]any)["replayed"] != nil {
		t.Fatalf("retry: %v", got)
	}
	hangUp()
	if list := tabs.List(); len(list) != 0 {
		t.Fatalf("the app's connection closed and its tabs stayed: %+v", list)
	}
	for _, q := range []struct {
		text sqltext.SQL
		args []any
	}{{"SELECT COUNT(*) FROM events WHERE payload LIKE '%webtab%' OR payload LIKE ? ESCAPE '\\'", []any{sqltext.LikeContains(token)}},
		{"SELECT COUNT(*) FROM rpc_replies WHERE params LIKE ? ESCAPE '\\' OR method LIKE 'webtab.%'", []any{sqltext.LikeContains(token)}}} {
		var n int
		if err := d.QueryRow(string(q.text), q.args...).Scan(&n); err != nil || n != 0 {
			t.Errorf("%s: %d %v", q.text, n, err)
		}
	}
	if strings.Contains(logged.String(), token) {
		t.Errorf("the token was logged: %s", logged.String())
	}
}

func TestAnAgentCannotTellOrDropATab(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker")
	tabs := New()
	var logged strings.Builder
	call, hangUp := open(t, tabs, d, &logged, teamtest.Key(t, home, "gp/worker"))
	defer hangUp()
	got := call("webtab.set", `"tab":"t1","url":"u","title":"","endpoint":"http://127.0.0.1:4100/`+token+`","request_id":"r1"`)
	if errText(got) == "" || len(tabs.List()) != 0 {
		t.Fatalf("an agent told a tab: %v", got)
	}
	if got := call("webtab.drop", `"tab":"t1","request_id":"r2"`); errText(got) == "" {
		t.Fatalf("an agent dropped a tab: %v", got)
	}
	if strings.Contains(logged.String(), token) {
		t.Errorf("the token was logged on a refusal: %s", logged.String())
	}
}

func TestAReconnectedAppKeepsItsTabsWhenTheOldConnectionCloses(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker")
	tabs := New()
	var logged strings.Builder
	set := func(call func(string, string) map[string]any, tab, rid string) {
		if got := call("webtab.set", `"tab":"`+tab+`","url":"u","title":"","endpoint":"http://127.0.0.1:4100/`+token+`","request_id":"`+rid+`"`); errText(got) != "" {
			t.Fatal(got)
		}
	}
	old, closeOld := open(t, tabs, d, &logged, "")
	set(old, "t1", "r1")
	set(old, "t2", "r2")
	now, closeNow := open(t, tabs, d, &logged, "")
	defer closeNow()
	set(now, "t1", "r3")
	closeOld()
	if list := tabs.List(); len(list) != 1 || list[0].ID != "t1" {
		t.Fatalf("after the old connection closed: %+v", list)
	}
}
