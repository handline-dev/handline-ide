package db

import "testing"

func TestChatSessionOwnershipAndReplay(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO agent_state(agent, state, updated, account, runs_chat) VALUES('agent', 'IDLE', 1, 'account', 1)"); err != nil {
		t.Fatal(err)
	}
	for _, session := range []string{"one", "one", "two", "two"} {
		if err := RecordChatSession(q, "agent", "account", session); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := q.QueryRow("SELECT COUNT(*) FROM events WHERE kind = 'chat_session'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("count %d, error %v", count, err)
	}
	if session, err := LiveChatSession(q, "agent"); err != nil || session != "two" {
		t.Fatalf("session %q, error %v", session, err)
	}
	if _, err := q.Exec("UPDATE agent_state SET account = 'other' WHERE agent = 'agent'"); err != nil {
		t.Fatal(err)
	}
	if session, err := LiveChatSession(q, "agent"); err != nil || session != "" {
		t.Fatalf("old account session %q, error %v", session, err)
	}
	if err := RecordChatSession(q, "agent", "other", "two"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("UPDATE agent_state SET closed_at = 1 WHERE agent = 'agent'"); err != nil {
		t.Fatal(err)
	}
	if session, err := LiveChatSession(q, "agent"); err != nil || session != "" {
		t.Fatalf("closed session %q, error %v", session, err)
	}
}

func TestChatSessionResumeRecordsEachLaunchOnlyOnce(t *testing.T) {
	q := open(t)
	for _, launch := range []string{"one", "one", "two", "two"} {
		if err := RecordChatSession(q, "agent", "account", "same-session", launch); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := q.QueryRow("SELECT COUNT(*) FROM events WHERE agent='agent' AND kind='chat_session'").Scan(&count); err != nil || count != 2 {
		t.Fatalf("count %d, error %v", count, err)
	}
}
