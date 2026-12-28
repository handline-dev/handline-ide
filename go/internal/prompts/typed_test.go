package prompts

import (
	"context"
	"testing"
)

// A person's words answer the question a Chat session waits on, the open one of several, and the row says who answered; a permission
// prompt, a row no call waits on, and an agent with no prompt open, are not answered by words.
func TestTypedWordsAnswerTheOpenQuestionOnly(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	agentKey := backendKey(e)
	if id, err := e.AnswerTyped(agentKey, "hello", "casey", "p2"); id != 0 || err != nil {
		t.Fatalf("no prompt open: %d %v", id, err)
	}

	in := map[string]any{"questions": []any{
		map[string]any{"question": "Pick a color", "options": []any{map[string]any{"label": "Red"}}},
		map[string]any{"question": "Which work?", "options": []any{map[string]any{"label": "Mine"}}},
	}}
	call, b := askStream(t, context.Background(), e, "AskUserQuestion", in)
	if _, err := answers(e, b.Fingerprint, "1"); err != nil {
		t.Fatal(err)
	}
	b = nextOpen(t, e, b.ID)
	if id, err := e.AnswerTyped(agentKey, " the other one ", "casey", "p2"); id != b.ID || err != nil {
		t.Fatalf("the open question is answered: %d %v", id, err)
	}
	s := got(t, call)
	ans, _ := s.a.Input["answers"].(map[string]any)
	if !s.a.Allow || ans["Pick a color"] != "Red" || ans["Which work?"] != "the other one" {
		t.Fatalf("%+v", s.a)
	}
	var label, note, by string
	if err := e.DB.QueryRow("SELECT answer_label, answer_note, answer_by FROM prompt_blocks WHERE id = ?", b.ID).Scan(&label, &note, &by); err != nil {
		t.Fatal(err)
	}
	if label != "Answered" || note != "the other one" || by != "casey" {
		t.Fatal(label, note, by)
	}

	call, b = askStream(t, context.Background(), e, "Bash", map[string]any{"command": "ls"})
	if id, err := e.AnswerTyped(agentKey, "no", "casey", "p2"); id != 0 || err != nil {
		t.Fatalf("a permission prompt is not answered by words: %d %v", id, err)
	}
	if open, _ := e.OpenOf(agentKey); open == nil || open.ID != b.ID || open.AnsweredAt.Valid {
		t.Fatal("the permission prompt stays open and unanswered")
	}
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	got(t, call)

	// A question row open with no call waiting on it (the daemon just restarted) is not answered by words either.
	if _, err := e.DB.Exec("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) "+
		"VALUES(?, 'question', 'q', 'Which work?', '[]', '{\"source\":\"stream\"}', 1, 1)", agentKey); err != nil {
		t.Fatal(err)
	}
	if id, err := e.AnswerTyped(agentKey, "mine", "casey", "p2"); id != 0 || err != nil {
		t.Fatalf("a row no call waits on is not answered: %d %v", id, err)
	}
}
