package db

import "testing"

func TestCurrentSessionUsesOnlyCurrentStart(t *testing.T) {
	const tagged, untagged = true, false
	q := open(t)
	add := func(kind string, at int, payload string) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'agent', ?, ?)", at, kind, payload); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want string, identified bool) {
		t.Helper()
		got, _, ok, _, err := CurrentSession(q, "agent")
		if err != nil || got != want || ok != identified {
			t.Fatalf("session = %q, identified = %v, error = %v; want %q, %v", got, ok, err, want, identified)
		}
	}
	check("", untagged)
	add("session_prepared", 1, `{"launch":"one"}`)
	add("SessionStart", 2, `{"handline_launch":"one","session_id":"old"}`)
	check("old", tagged)
	add("session_prepared", 3, `{"launch":"two"}`)
	add("SessionStart", 9, `{"handline_launch":"one","session_id":"old"}`)
	check("", tagged)
	add("SessionStart", 4, `{"handline_launch":"two","session_id":"new"}`)
	check("new", tagged)
	add("SessionStart", 5, `{"handline_launch":"two","session_id":"cleared"}`)
	check("cleared", tagged)
	add("SessionStart", 4, `{"handline_launch":"two","session_id":"new"}`)
	check("cleared", tagged)
	add("SessionStart", 5, `{"handline_launch":"two","session_id":"new"}`)
	check("", tagged)
	add("chat_session", 6, `{"launch":"two","session_id":"chat"}`)
	check("chat", tagged)
}

func TestCurrentSessionLegacyHooksAndResume(t *testing.T) {
	const tagged, untagged, prepared, unprepared = true, false, true, false
	q := open(t)
	add := func(kind string, at int, payload string) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(?,'agent',?,?)", at, kind, payload); err != nil {
			t.Fatal(err)
		}
	}
	check := func(want, wantNode string, tagged, prepared bool) {
		t.Helper()
		got, node, isTagged, isPrepared, err := CurrentSession(q, "agent")
		if err != nil || got != want || node != wantNode || isTagged != tagged || isPrepared != prepared {
			t.Fatalf("got %q %q %v %v %v; want %q %q %v %v", got, node, isTagged, isPrepared, err, want, wantNode, tagged, prepared)
		}
	}
	add("SessionStart", 10, `{"session_id":"old"}`)
	check("old", "", untagged, unprepared)
	add("session_prepared", 20, `{"launch":"new","node":"runner","resumes":"resumed"}`)
	check("resumed", "runner", tagged, prepared)
	add("SessionStart", 19, `{"session_id":"late-old"}`)
	check("resumed", "runner", tagged, prepared)
	add("SessionStart", 21, `{"session_id":"legacy"}`)
	check("legacy", "runner", tagged, prepared)
	add("session_prepared", 22, `{"launch":"fresh","node":""}`)
	check("", "", tagged, prepared)
	add("chat_session", 25, `{"launch":"new","session_id":"stale-chat"}`)
	check("", "", tagged, prepared)
}

func TestCurrentSessionDoesNotDependOnAReusedPersonStoreID(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO p_7031.session_starts(id,agent,ts,cause,resumed,text,prompt,launch) VALUES(7,'agent',1,'wake',0,'','','old')"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','session_prepared','{\"launch\":\"old\"}'),(2,'agent','SessionStart','{\"handline_launch\":\"old\",\"session_id\":\"old-session\"}')"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("DELETE FROM p_7031.session_starts WHERE id=7"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO p_7031.session_starts(id,agent,ts,cause,resumed,text,prompt,launch) VALUES(7,'agent',3,'wake',0,'','','new')"); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(3,'agent','session_prepared','{\"launch\":\"new\"}'),(4,'agent','SessionStart','{\"handline_launch\":\"old\",\"session_id\":\"old-session\"}')"); err != nil {
		t.Fatal(err)
	}
	session, _, tagged, prepared, err := CurrentSession(q, "agent")
	if err != nil || !tagged || !prepared || session != "" {
		t.Fatalf("session %q tagged %v prepared %v err %v", session, tagged, prepared, err)
	}
}
