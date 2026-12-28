package requestref

import (
	"encoding/json"
	"errors"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestResolveTakesAnIdOrARefOnlyForAViewerWhoMayReadIt(t *testing.T) {
	home := t.TempDir()
	q, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	// all three begin 3f9a0c; alice may not read 3, bob to carol
	if _, err := q.Exec("INSERT INTO board_requests(id, requester, target, body, state, kind, ts, ref) VALUES" +
		"(1, 'alice', 'bob', 'one', 'landed', 'ask', 1, '3f9a0c71be2d'), (2, 'bob', 'alice', 'two', 'landed', 'ask', 1, '3f9a0c00aa11'), " +
		"(3, 'bob', 'carol', 'three', 'landed', 'ask', 1, '3f9a0cffff00')"); err != nil {
		t.Fatal(err)
	}
	code := func(err error) string {
		if e, ok := err.(*rpc.Error); ok {
			return e.Code
		}
		return ""
	}
	for _, c := range []struct {
		name   string
		value  any
		viewer string
		want   int64
		code   string
	}{
		{"an old integer", json.Number("1"), "alice", 1, ""},
		{"the full ref", "3f9a0c71be2d", "alice", 1, ""},
		{"msg_ and the hash, any case", "MSG_3F9A0C00AA11", "alice", 2, ""}, // local-ref-ok: names are the feature under test
		{"msg_ and a unique prefix", "msg_3f9a0c7", "alice", 1, ""},         // local-ref-ok: names are the feature under test
		{"a # names a PR", "#3", "alice", 0, "bad_request"},
		{"so does # and a hash", "#3f9a0c00aa11", "alice", 0, "bad_request"},
		{"a unique prefix", "3f9a0c7", "alice", 1, ""},
		{"a prefix two readable requests share", "3f9a0c", "alice", 0, "bad_request"},
		{"one readable among three is no longer ambiguous", "3f9a0c", "carol", 3, ""},
		{"a stranger's ref", "3f9a0cffff00", "alice", 0, "not_found"},
		{"a stranger's integer", json.Number("3"), "alice", 0, "not_found"},
		{"a missing integer", json.Number("99"), "alice", 0, "not_found"},
		{"the founder reads any", "3f9a0cffff00", actor.OwnerKey, 3, ""},
		{"too short a prefix", "3f9a0", "alice", 0, "bad_request"},
		{"not hex", "zzzzzz", "alice", 0, "bad_request"},
		{"a boolean", true, "alice", 0, "bad_request"},
	} {
		got, err := Resolve(q, c.value, c.viewer, "id")
		if got != c.want || code(err) != c.code {
			t.Errorf("%s: %d %v, want %d %q", c.name, got, err, c.want, c.code)
		}
	}
}

func TestAHashMarkWhereAMessageIsNamedSaysItIsAPR(t *testing.T) {
	if got := PRRefusal("#42"); got != "#42 is PR 42; a message is named msg_<hash>" {
		t.Fatal(got)
	}
	if got := PRRefusal("#abc"); got != "#abc: a # names a pull request; a message is named msg_<hash>" {
		t.Fatal(got)
	}
}

// A person's chat with an agent is theirs alone to read, an owner's included; every other request any person reads, as tasks are
// shared.
func TestAPersonsChatWithAnAgentIsTheirsToRead(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Exec("INSERT INTO board_requests(id, requester, target, body, state, kind, ts, ref) VALUES" +
		"(1, 'p2', 'a5', 'hi', 'landed', 'say', 1, 'aa0000000001'), (2, 'a5', 'p2', 'hello', 'landed', 'say', 1, 'aa0000000002'), " +
		"(3, 'a5', 'p2', 'A or B?', 'landed', 'ask', 1, 'aa0000000003'), (4, 'a5', 'a6', 'go', 'landed', 'say', 1, 'aa0000000004')"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		viewer string
		id     int64
		may    bool
	}{
		{"p2", 1, true}, {"p2", 2, true}, {"p1", 1, false}, {"p3", 2, false},
		{"p1", 3, true}, {"p3", 4, true}, {"a6", 1, false},
	} {
		var requester, target string
		if err := q.QueryRow("SELECT requester, target FROM requests WHERE id = ?", c.id).Scan(&requester, &target); err != nil {
			t.Fatal(err)
		}
		if got := MayRead(q, c.viewer, c.id, requester, target); got != c.may {
			t.Errorf("%s reads %d: %v, want %v", c.viewer, c.id, got, c.may)
		}
	}
}

// A person works with an agent's session through a seat of their own, made on first use; its owner, through the agent's own row. An agent
// is judged as its owner (the install owner when it has none), a person's seat as its person; a caller that is neither a person nor an
// agent reaches the agent itself. Another person's seat is refused to all but its person.
func TestASessionMethodReachesOnlyTheCallersOwnSeat(t *testing.T) {
	q, err := storetest.OpenAt(t, filepath.Join(t.TempDir(), "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer q.Close()
	if _, err := q.Exec("INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO workspaces(id, name, folder, session_mode, created_at) VALUES(1, 'w', '', 'chat', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO agents(id, workspace, name, owner, model, effort, created_at) VALUES" +
		"(1, 1, 'mine', 'p1', 'sonnet', 'medium', 0), (2, 1, 'kims', 'p2', 'sonnet', 'medium', 0), (3, 1, 'kimhelper', 'p2', 'sonnet', 'medium', 0), " +
		"(4, 1, 'nobody', '', 'sonnet', 'medium', 0)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO agents(id, workspace, name, owner, model, effort, created_at, hired_from) VALUES" +
		"(5, 1, 'mine-2', 'p1', 'sonnet', 'medium', 0, 'a1')"); err != nil {
		t.Fatal(err)
	}
	seat := func(viewer, agent string) string {
		t.Helper()
		s, err := SessionSeat(q, viewer, agent)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	kimsOfMine := seat("p2", "a1")
	foundersOfKims := seat("a4", "a2")
	if kimsOfMine == "a1" || foundersOfKims == "a2" || kimsOfMine == foundersOfKims {
		t.Fatalf("Kim's seat of mine %s, the founder's seat of kims %s", kimsOfMine, foundersOfKims)
	}
	for _, c := range []struct{ viewer, agent, want string }{
		{"a3", "a1", kimsOfMine}, {"a3", "a2", "a2"}, {"a3", "a3", "a3"},
		{"a4", "a1", "a1"}, {"p1", "a2", foundersOfKims},
		{"a1", "a1", "a1"}, {"p1", "a4", "a4"},
		{kimsOfMine, "a1", kimsOfMine}, {kimsOfMine, "a2", "a2"}, {"p1", kimsOfMine, "a1"},
		{"", "a2", "a2"}, {"w1", "a2", "a2"},
		{"p1", "a5", "a5"}, {"a4", "a5", "a5"}, {"p2", "a5", kimsOfMine}, {"a3", "a5", kimsOfMine},
	} {
		if got := seat(c.viewer, c.agent); got != c.want {
			t.Errorf("%q on %s reached %s, want %s", c.viewer, c.agent, got, c.want)
		}
	}
	gate := func(err error) string {
		var e *rpc.Error
		if errors.As(err, &e) {
			g, _ := e.Data["gate"].(string)
			return g
		}
		if err != nil {
			t.Fatal(err)
		}
		return ""
	}
	for _, c := range []struct{ viewer, agent, gate string }{
		{"p2", kimsOfMine, ""}, {"p1", kimsOfMine, "owner"}, {"p2", "a1", "owner"}, {"p1", "a1", ""}, {"", kimsOfMine, ""},
	} {
		if got := gate(SessionRefusal(q, c.viewer, c.agent)); got != c.gate {
			t.Errorf("%q watching %s: gate %q, want %q", c.viewer, c.agent, got, c.gate)
		}
	}
}
