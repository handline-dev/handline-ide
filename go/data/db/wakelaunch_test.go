package db

import "testing"

func TestWakePreparedFindsOnlyItsOwnLaunch(t *testing.T) {
	q := open(t)
	if _, _, _, _, found, _, err := WakePrepared(q, "a", "wake"); err != nil || found {
		t.Fatalf("missing wake found=%v err=%v", found, err)
	}
	if _, err := AddEvent(q, "a", SessionPreparedKind, KV{K: "wake", V: "wake"}, KV{K: "launch", V: "first"}, KV{K: "node", V: "runner"}, KV{K: "resumes", V: "session"}, KV{K: "account", V: "account"}); err != nil {
		t.Fatal(err)
	}
	launch, node, resumes, account, found, newest, err := WakePrepared(q, "a", "wake")
	if err != nil || !found || !newest || launch != "first" || node != "runner" || resumes != "session" || account != "account" {
		t.Fatalf("launch=%q node=%q resumes=%q account=%q found=%v newest=%v err=%v", launch, node, resumes, account, found, newest, err)
	}
	if _, err := AddEvent(q, "a", SessionPreparedKind, KV{K: "launch", V: "hand"}); err != nil {
		t.Fatal(err)
	}
	_, _, _, _, found, newest, err = WakePrepared(q, "a", "wake")
	if err != nil || !found || newest {
		t.Fatalf("found=%v newest=%v err=%v", found, newest, err)
	}
}

func TestSessionForLaunchDoesNotUseANewerSession(t *testing.T) {
	q := open(t)
	if _, err := AddEvent(q, "a", "SessionStart", KV{K: "handline_launch", V: "old"}, KV{K: "session_id", V: "one"}); err != nil {
		t.Fatal(err)
	}
	if _, err := AddEvent(q, "a", "SessionStart", KV{K: "handline_launch", V: "new"}, KV{K: "session_id", V: "two"}); err != nil {
		t.Fatal(err)
	}
	if got, err := SessionForLaunch(q, "a", "old", ""); err != nil || got != "one" {
		t.Fatalf("old session=%q err=%v", got, err)
	}
	if got, err := SessionForLaunch(q, "a", "missing", "resume"); err != nil || got != "resume" {
		t.Fatalf("resumed session=%q err=%v", got, err)
	}
}
