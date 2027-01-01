package db

import "testing"

func TestConversationsBeganUsesTheCurrentLaunch(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO agent_state(agent,state,updated) VALUES('agent','IDLE',1)"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec(`INSERT INTO p_7031.session_starts(agent,ts,session_id,cause,resumed,text,prompt,launch) VALUES
		('agent',10,'old','wake',0,'','','old'),
		('agent',30,'new','wake',0,'','','new'),
		('agent',40,'new','wake',1,'','','resume'),
		('agent',50,'old','wake',1,'','','old-late')`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES
		(10,'agent','session_prepared','{"launch":"old"}'),
		(11,'agent','SessionStart','{"handline_launch":"old","session_id":"old"}'),
		(30,'agent','session_prepared','{"launch":"new"}'),
		(31,'agent','SessionStart','{"handline_launch":"new","session_id":"new"}'),
		(50,'agent','SessionStart','{"handline_launch":"old","session_id":"old"}')`); err != nil {
		t.Fatal(err)
	}
	began, err := ConversationsBegan(q, "main", "main")
	checkConversationStart(t, began, err, "new", 30)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(60,'agent','session_prepared','{"launch":"resume","resumes":"new"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 30 {
		t.Fatalf("resumed began=%v: %v", began, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(61,'agent','SessionStart','{"session_id":"old"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 30 {
		t.Fatalf("untagged old start: %v: %v", began, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(62,'agent','session_prepared','{"launch":"other","resumes":"old"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 10 {
		t.Fatalf("different resume: %v: %v", began, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(63,'agent','SessionStart','{"handline_launch":"other","session_id":"cleared"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 0 {
		t.Fatalf("cleared: %v: %v", began, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(64,'agent','session_prepared','{"launch":"remote","node":"runner","resumes":"old"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 0 {
		t.Fatalf("remote launch: %v: %v", began, err)
	}
	if _, err := q.Exec(`UPDATE agent_state SET node='runner' WHERE agent='agent'`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "runner", "main")
	if err != nil || began["agent"].Began != 10 {
		t.Fatalf("runner launch: %v: %v", began, err)
	}
	if _, err := q.Exec(`UPDATE agent_state SET node=NULL WHERE agent='agent'`); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(65,'agent','session_prepared','{"resumes":"old"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 0 {
		t.Fatalf("untagged launch: %v: %v", began, err)
	}
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(70,'agent','session_prepared','{"launch":"unknown"}')`); err != nil {
		t.Fatal(err)
	}
	began, err = ConversationsBegan(q, "main", "main")
	if err != nil || began["agent"].Began != 0 {
		t.Fatalf("unknown began=%v: %v", began, err)
	}
}

func checkConversationStart(t *testing.T, got map[string]ConversationStart, err error, launch string, began int64) {
	t.Helper()
	if err != nil || got["agent"].Launch != launch || got["agent"].Began != began {
		t.Fatalf("conversation start = %v: %v", got, err)
	}
}
