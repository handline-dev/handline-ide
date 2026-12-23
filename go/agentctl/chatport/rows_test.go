package chatport

import (
	"context"
	"errors"
	"testing"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/agentctl/agent/claudecode"
	"github.com/handline/handline/go/agentctl/holder"
)

type rowChat struct{ claudecode.Driver }

type noBackgroundChat struct{ rowChat }

func (noBackgroundChat) StopTaskLine(string, string) []byte { return nil }

func (rowChat) Rows([]byte) []agent.Row {
	return []agent.Row{{Kind: "text", Body: map[string]any{"text": "hello"}}}
}

func (rowChat) Usage([]byte) (agent.Usage, bool) {
	return agent.Usage{Session: "session", Request: "message"}, true
}

func TestRowsRetryBeforeHandlingRecord(t *testing.T) {
	attempts := 0
	port := &Port{OnRows: func(name, instance string, seq int64, rows []agent.Row) error {
		attempts++
		if name != "agent" || instance != "holder" || seq != 7 || len(rows) != 1 {
			t.Fatalf("unexpected record: %s %s %d %+v", name, instance, seq, rows)
		}
		if attempts < 3 {
			return errors.New("temporary")
		}
		return nil
	}}
	if !port.rows(context.Background(), "agent", rowChat{}, holder.Record{ID: "holder", Seq: 7, Line: []byte(`{}`)}) || attempts != 3 {
		t.Fatalf("attempts %d", attempts)
	}
}

func TestUsageIsRetriedBeforeAcknowledgement(t *testing.T) {
	attempts := 0
	port := &Port{OnUsage: func(name string, usage agent.Usage) error {
		attempts++
		if name != "agent" || usage.Session != "session" || usage.Request != "message" {
			t.Fatalf("unexpected usage: %s %+v", name, usage)
		}
		if attempts == 1 {
			return errors.New("temporary")
		}
		return nil
	}}
	if !port.rows(context.Background(), "agent", rowChat{}, holder.Record{ID: "holder", Seq: 8, Line: []byte(`{}`)}) || attempts != 2 {
		t.Fatalf("attempts %d", attempts)
	}
}

func TestSessionIdentityIsStoredBeforeAcknowledgement(t *testing.T) {
	attempts := 0
	port := &Port{SaveSession: func(name, session string) error {
		attempts++
		if name != "agent" || session != "session" {
			t.Fatalf("unexpected session %q %q", name, session)
		}
		if attempts == 1 {
			return errors.New("temporary")
		}
		return nil
	}}
	record := holder.Record{ID: "holder", Seq: 1, Line: []byte(`{"type":"system","subtype":"init","session_id":"session"}`)}
	if !port.rows(context.Background(), "agent", rowChat{}, record) || attempts != 2 {
		t.Fatalf("attempts %d", attempts)
	}
}

func TestStopBackgroundSkipsUnsupportedCommands(t *testing.T) {
	port := &Port{Chat: func(string) agent.Chat { return noBackgroundChat{} }, Write: func(string, []byte) error {
		t.Fatal("unsupported command was written")
		return nil
	}}
	count, err := port.StopBackground("agent", []string{"job"})
	if err != nil || count != 0 {
		t.Fatalf("count %d, error %v", count, err)
	}
}

func TestRowsStopsRetryOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	port := &Port{OnRows: func(string, string, int64, []agent.Row) error {
		cancel()
		return errors.New("temporary")
	}}
	if port.rows(ctx, "agent", rowChat{}, holder.Record{ID: "holder", Seq: 1, Line: []byte(`{}`)}) {
		t.Fatal("cancelled write succeeded")
	}
}
