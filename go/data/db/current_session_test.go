package db

import (
	"fmt"
	"testing"

	"github.com/handline/handline/go/kit/sqltext"
)

func TestCurrentHookLaunchUsesTheNewestPreparation(t *testing.T) {
	const current, replaced = true, false
	q := open(t)
	check := func(launch string, want bool) {
		t.Helper()
		got, err := EndsCurrentTurn(q, "agent", TurnEnd{Kind: "Stop", Launch: launch})
		if err != nil || got != want {
			t.Fatalf("launch %q: got %v, %v; want %v", launch, got, err, want)
		}
	}
	check("old", current)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','session_prepared','{}')`); err != nil {
		t.Fatal(err)
	}
	check("old", current)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(2,'agent','session_prepared','{"launch":"new"}')`); err != nil {
		t.Fatal(err)
	}
	check("new", current)
	check("old", replaced)
	check("", replaced)
}

func TestLaunchSessionIdentityIgnoresReplacedHooks(t *testing.T) {
	for _, lateKind := range []string{"Stop", "StopFailure", "SessionStart"} {
		for _, resumed := range []bool{false, true} {
			q := open(t)
			oldSession, newSession := "old", "new"
			if resumed {
				oldSession = newSession
			}
			for _, event := range []struct{ kind, payload string }{
				{"session_prepared", `{"launch":"new"}`},
				{"SessionStart", `{"session_id":"` + newSession + `","handline_launch":"new"}`},
				{lateKind, `{"session_id":"` + oldSession + `","handline_launch":"old","inferred_turn":true}`},
			} {
				if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent',?,?)", event.kind, event.payload); err != nil {
					t.Fatal(err)
				}
			}
			session, launch, err := LaunchSessionIdentity(q, "agent")
			if err != nil || session != newSession || launch != "new" {
				t.Fatalf("%s resumed=%v: %q %q %v", lateKind, resumed, session, launch, err)
			}
		}
	}
}

func TestLaunchSessionIdentityWithoutTaggedPreparationUsesStart(t *testing.T) {
	for _, prepared := range []bool{false, true} {
		q := open(t)
		if prepared {
			if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','session_prepared','{}')`); err != nil {
				t.Fatal(err)
			}
		}
		launch := "launch"
		if prepared {
			launch = ""
		}
		if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(2,'agent','SessionStart',?),(3,'agent','Stop',?)", `{"session_id":"s","handline_launch":"`+launch+`"}`, `{"session_id":"other","handline_launch":"old"}`); err != nil {
			t.Fatal(err)
		}
		session, gotLaunch, err := LaunchSessionIdentity(q, "agent")
		if err != nil || session != "s" || gotLaunch != launch {
			t.Fatalf("prepared=%v: %q %q %v", prepared, session, gotLaunch, err)
		}
	}
}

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

func TestLaunchUnpromptedUsesTheCurrentLaunchAndItsResume(t *testing.T) {
	for _, test := range []struct {
		name   string
		events sqltext.SQL
		want   bool
	}{
		{"old hook replayed", `(1,'agent','SessionStart','{"handline_launch":"old","session_id":"old","source":"startup"}'),(2,'agent','UserPromptSubmit','{"session_id":"old"}'),(3,'agent','session_prepared','{"launch":"new"}'),(4,'agent','SessionStart','{"handline_launch":"new","session_id":"new","source":"startup"}'),(5,'agent','SessionStart','{"handline_launch":"old","session_id":"old","source":"resume"}')`, true},
		{"start before launching", `(1,'agent','session_prepared','{"launch":"new"}'),(2,'agent','SessionStart','{"handline_launch":"new","session_id":"new","source":"startup"}'),(3,'agent','launching','{}')`, true},
		{"resume before hook", `(1,'agent','SessionStart','{"session_id":"old","source":"startup"}'),(2,'agent','UserPromptSubmit','{"session_id":"old"}'),(3,'agent','session_prepared','{"launch":"new","resumes":"old"}')`, false},
		{"resume after hook", `(1,'agent','SessionStart','{"session_id":"old","source":"startup"}'),(2,'agent','UserPromptSubmit','{"session_id":"old"}'),(3,'agent','session_prepared','{"launch":"new","resumes":"old"}'),(4,'agent','SessionStart','{"session_id":"old","source":"resume","handline_launch":"new"}')`, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec(string("INSERT INTO events(ts,agent,kind,payload) VALUES " + test.events)); err != nil {
				t.Fatal(err)
			}
			got, err := LaunchUnprompted(q, "agent")
			if err != nil || got != test.want {
				t.Fatalf("unprompted=%v err=%v", got, err)
			}
		})
	}
}

func TestLaunchSessionWaitsForPreparationAndItsOwnStart(t *testing.T) {
	q := open(t)
	add := func(kind, payload string) {
		t.Helper()
		if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(10,'agent',?,?)", kind, payload); err != nil {
			t.Fatal(err)
		}
	}
	want := func(session, launch string) {
		t.Helper()
		got, gotLaunch, err := LaunchSessionIdentity(q, "agent")
		if err != nil || got != session || gotLaunch != launch {
			t.Fatalf("session=%q launch=%q err=%v; want %q %q", got, gotLaunch, err, session, launch)
		}
	}
	add("session_prepared", `{"launch":"old"}`)
	old, err := LatestPrepared(q, "agent")
	if err != nil {
		t.Fatal(err)
	}
	add("SessionStart", `{"handline_launch":"old","session_id":"old-session"}`)
	want("old-session", "old")
	add("launching", fmt.Sprintf(`{"prepared_before":%d}`, old))
	want("", "")
	add("session_prepared", `{"launch":"new","resumes":"old-session"}`)
	want("", "")
	add("SessionStart", `{"handline_launch":"old","session_id":"old-session"}`)
	want("", "")
	add("SessionStart", `{"handline_launch":"new","session_id":"new-session"}`)
	want("new-session", "new")
	add("launching", fmt.Sprintf(`{"prepared_before":%d}`, old))
	want("new-session", "new")
	add("launching", `{}`)
	want("new-session", "new")
}

func TestLaunchSessionIdentityUsesTheSelectedRowsLaunch(t *testing.T) {
	for _, test := range []struct{ name, prep, kind, payload, session, launch string }{
		{"untagged start", `{"launch":"new"}`, "SessionStart", `{"session_id":"s"}`, "s", ""},
		{"chat session", `{"launch":"new"}`, "chat_session", `{"session_id":"s","launch":"new"}`, "s", "new"},
		{"resume without start", `{"launch":"new","resumes":"s"}`, "", "", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			q := open(t)
			if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','session_prepared',?)", test.prep); err != nil {
				t.Fatal(err)
			}
			if test.kind != "" {
				if _, err := q.Exec("INSERT INTO events(ts,agent,kind,payload) VALUES(2,'agent',?,?)", test.kind, test.payload); err != nil {
					t.Fatal(err)
				}
			}
			session, launch, err := LaunchSessionIdentity(q, "agent")
			if err != nil || session != test.session || launch != test.launch {
				t.Fatalf("session=%q launch=%q error=%v", session, launch, err)
			}
		})
	}
}

func TestLaunchSessionWithoutPreparedEventUsesTheLegacyStart(t *testing.T) {
	q := open(t)
	if _, err := q.Exec(`INSERT INTO events(ts,agent,kind,payload) VALUES(1,'agent','SessionStart','{"session_id":"legacy"}'),(2,'agent','launching','{}')`); err != nil {
		t.Fatal(err)
	}
	session, err := LaunchSession(q, "agent")
	if err != nil || session != "legacy" {
		t.Fatalf("session=%q err=%v", session, err)
	}
}
