package taskwrites

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/lessons"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent keeps and merges its own lessons, a full set is refused with the way to merge, anyone lists them, and only the founder removes
// one.
func TestAnAgentKeepsItsLessonsAndTheFounderRemovesOne(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/other")
	worker := teamtest.Key(t, home, "gp/worker")
	exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'story part', %q, 'gp', 1), (2, 'not mine', 'gp/other', 'gp', 1)", worker))
	as := lessonCaller(t, d)
	id := func(r map[string]any) float64 {
		t.Helper()
		res, _ := r["result"].(map[string]any)
		if res == nil {
			t.Fatalf("%v", r)
		}
		return res["id"].(float64)
	}
	one := id(as(worker, "lesson.add", `"text":"say what is left out","task":1,`))
	two := id(as(worker, "lesson.add", `"text":"say what was left out","task":1,`))
	if got := errText(as(worker, "lesson.add", `"text":"x","task":99,`)); !strings.Contains(got, "no task T99") {
		t.Errorf("a lesson on no task: %q", got)
	}
	if got := errText(as(worker, "lesson.add", `"text":"x","task":2,`)); !strings.Contains(got, "not your task") {
		t.Errorf("a lesson on another's task: %q", got)
	}
	if got := errText(as(worker, "lesson.add", `"text":"two\nlines","task":1,`)); !strings.Contains(got, "one line") {
		t.Errorf("a lesson over two lines: %q", got)
	}
	long := strings.Repeat("y", 480)
	for i := 0; ; i++ {
		r := as(worker, "lesson.add", fmt.Sprintf(`"text":%q,"task":1,`, long))
		if got := errText(r); got != "" {
			if !strings.Contains(got, "hl lesson merge") || strings.Contains(got, "--said") {
				t.Fatalf("a full set: %q", got)
			}
			break
		}
		if i > 60 {
			t.Fatal("never full")
		}
	}
	if got := errText(as(teamtest.Key(t, home, "gp/other"), "lesson.merge", fmt.Sprintf(`"ids":[%v,%v],"text":"x",`, one, two))); !strings.Contains(got, "not one of your live lessons") {
		t.Errorf("another agent's merge: %q", got)
	}
	if got := errText(as(worker, "lesson.merge", fmt.Sprintf(`"ids":[%v,%v],"text":"x",`, one, one))); !strings.Contains(got, "two or more different") {
		t.Errorf("a merge of one lesson twice: %q", got)
	}
	merged := id(as(worker, "lesson.merge", fmt.Sprintf(`"ids":[%v,%v],"text":"say what is left out, and why",`, one, two)))
	if got := errText(as(worker, "lesson.remove", fmt.Sprintf(`"id":%v,`, merged))); got == "" {
		t.Error("an agent removed a lesson")
	}
	if r := as("", "lesson.remove", fmt.Sprintf(`"id":%v,`, merged)); errText(r) != "" {
		t.Fatalf("the founder's remove: %v", r)
	}
	list := as("", "lessons.list", fmt.Sprintf(`"agent":%q,`, worker))["result"].(map[string]any)
	for _, it := range list["items"].([]any) {
		if text := it.(map[string]any)["text"]; text != long {
			t.Errorf("listed %v after its merge and removal", text)
		}
	}
}

// A lesson about the founder cites their own words (a comment or a message of theirs), is kept under their key by whichever agent adds
// it, any agent may merge them, and their own cap is apart from each agent's.
func TestALessonAboutTheFounderCitesTheirWordsAndHasItsOwnCap(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/other")
	worker, other := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/other")
	founder, err := addr.OwnerOf(d, worker)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'story part', %q, 'gp', 1)", worker))
	exec(t, d, fmt.Sprintf("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, %q, 'in Korean, please', 1), (8, 1, %q, 'noted', 2)",
		founder, worker))
	exec(t, d, fmt.Sprintf("INSERT INTO requests(id, ts, requester, target, body, state, kind, ref) VALUES(5, 1, %q, %q, 'short, please', 'landed', 'say', 'abcdef123456')",
		founder, worker))
	as := lessonCaller(t, d)
	if got := errText(as(worker, "lesson.add", `"text":"write in Korean","task":1,"about":"founder",`)); !strings.Contains(got, "said names the owner's own words") {
		t.Errorf("no citation: %q", got)
	}
	if got := errText(as(worker, "lesson.add", `"text":"write in Korean","task":1,"about":"founder","said":8,`)); !strings.Contains(got, "comment 8 is not the owner's") {
		t.Errorf("an agent's comment cited: %q", got)
	}
	for _, said := range []string{`7`, `"msg_abcdef1"`} {
		if r := as(worker, "lesson.add", `"text":"write in Korean","task":1,"about":"founder","said":`+said+`,`); errText(r) != "" {
			t.Fatalf("said %s: %v", said, r)
		}
	}
	list := func(whose string) []any {
		t.Helper()
		return as(worker, "lessons.list", fmt.Sprintf(`"agent":%q,`, whose))["result"].(map[string]any)["items"].([]any)
	}
	items := list(founder)
	if len(items) != 2 || items[0].(map[string]any)["text"] != "write in Korean" ||
		items[1].(map[string]any)["text"] != "write in Korean" || items[0].(map[string]any)["created_by"] != worker {
		t.Fatalf("the founder's lessons: %v", items)
	}
	stored, err := lessons.LiveLessons(d, founder)
	if err != nil || len(stored) != 2 || stored[0].Text != "write in Korean" || stored[0].Said != "comment 7" ||
		stored[1].Text != "write in Korean" || stored[1].Said != "msg_abcdef1" { // local-ref-ok
		t.Fatalf("the text and citations in storage: %+v, %v", stored, err)
	}
	if len(list(worker)) != 0 {
		t.Error("a lesson about the founder is kept as the agent's own")
	}
	ids := fmt.Sprintf(`[%v,%v]`, items[0].(map[string]any)["id"], items[1].(map[string]any)["id"])
	if r := as(other, "lesson.merge", `"ids":`+ids+`,"text":"write in Korean","about":"founder","said":7,`); errText(r) != "" {
		t.Fatalf("another agent's merge of the founder's: %v", r)
	}
	if items := list(founder); len(items) != 1 || items[0].(map[string]any)["created_by"] != other {
		t.Fatalf("after the merge: %v", items)
	}
	stored, err = lessons.LiveLessons(d, founder)
	if err != nil || len(stored) != 1 || stored[0].Text != "write in Korean" || stored[0].Said != "comment 7" {
		t.Fatalf("the merged text and citation in storage: %+v, %v", stored, err)
	}
	long := strings.Repeat("y", 460)
	for i := 0; ; i++ {
		got := errText(as(worker, "lesson.add", fmt.Sprintf(`"text":%q,"task":1,"about":"founder","said":7,`, long)))
		if got != "" {
			if !strings.Contains(got, "--about founder --said") {
				t.Fatalf("the founder's full set: %q", got)
			}
			break
		}
		if i > 60 {
			t.Fatal("never full")
		}
	}
	if got := errText(as(worker, "lesson.add", `"text":"say what is left out","task":1,`)); got != "" {
		t.Errorf("the founder's full set stopped the agent's own: %q", got)
	}
}

// lessonCaller calls a lessons method on d as agent ("" for the founder), each call with a request id of its own.
func lessonCaller(t *testing.T, d *sql.DB) func(agent, method, params string) map[string]any {
	n := 0
	return func(agent, method, params string) map[string]any {
		t.Helper()
		n++
		s := rpc.NewServer(auth{agent}, "x", store.LatestVersion(), "local", func(string, ...any) {})
		s.DB = d
		RegisterLessons(s)
		return call(t, s, fmt.Sprintf(`{"jsonrpc":"2.0","id":2,"method":%q,"params":{%s"request_id":"r%d"}}`, method, params, n))[0]
	}
}

func TestNamedOwnerRuleReviewUsesAgentScope(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/other")
	worker, other := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/other")
	founder, err := addr.OwnerOf(d, worker)
	if err != nil {
		t.Fatal(err)
	}
	temp, err := team.NewSeat(d, other, 0)
	if err != nil {
		t.Fatal(err)
	}
	const specific, shared = "Show both themes.", "Run the tests."
	if err := lessons.ReviseLessons(d, founder, []lessons.Revision{
		{Text: specific, For: []string{worker}}, {Text: shared, For: []string{"all"}},
	}, founder); err != nil {
		t.Fatal(err)
	}
	if err := lessons.SetRuleRoster(d, founder, []lessons.RuleAgent{{Key: worker}, {Key: other}}); err != nil {
		t.Fatal(err)
	}
	as := lessonCaller(t, d)
	for _, view := range []struct {
		name, agent string
		scoped      bool
		want        []string
	}{
		{"inventory", founder, false, []string{specific, shared}},
		{"matching agent", worker, true, []string{specific, shared}},
		{"other agent", other, true, []string{shared}},
		{"other agent's temp", temp, true, []string{shared}},
	} {
		t.Run(view.name, func(t *testing.T) {
			reply := as(worker, "lessons.list", fmt.Sprintf(`"agent":%q,"owner_rules":%t,`, view.agent, view.scoped))
			result, ok := reply["result"].(map[string]any)
			if !ok || result["agent"] != founder {
				t.Fatalf("owner rule reply: %v", reply)
			}
			var texts []string
			for _, item := range result["items"].([]any) {
				texts = append(texts, item.(map[string]any)["text"].(string))
			}
			if !slices.Equal(texts, view.want) {
				t.Fatalf("got %q, want %q", texts, view.want)
			}
		})
	}
}

// A person's rule lists as the rule alone, how often it was said and the quote kept, with the comment or chat message it was
// said in; an agent's own lesson is said once and has neither.
func TestAPersonsRuleListsItsCountAndQuote(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker")
	worker := teamtest.Key(t, home, "gp/worker")
	founder, err := addr.OwnerOf(d, worker)
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{`Use flat rows. (said 18 times; "No cards.", comment 7)`, `Subtract. (said 3 times; "Keep it simple.", msg_abcdef1)`,
		"by hand"} {
		if _, err := lessons.AddCitedLesson(d, founder, text, 4, "rules_fold", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := lessons.AddCitedLesson(d, worker, "Run the tests first.", 0, worker, ""); err != nil {
		t.Fatal(err)
	}
	as := lessonCaller(t, d)
	list := func(whose string) string {
		t.Helper()
		b, _ := json.Marshal(as(worker, "lessons.list", fmt.Sprintf(`"agent":%q,`, whose))["result"].(map[string]any)["items"])
		return regexp.MustCompile(`"created_at":"[^"]*",`).ReplaceAllString(string(b), "")
	}
	want := `[{"agent":"` + founder + `","count":18,"created_by":"rules_fold","id":1,"quote":{"comment":7,"task":4,"text":"No cards."},"task":4,"text":"Use flat rows."},` +
		`{"agent":"` + founder + `","count":3,"created_by":"rules_fold","id":2,"quote":{"message":"msg_abcdef1","task":4,"text":"Keep it simple."},"task":4,"text":"Subtract."},` +
		`{"agent":"` + founder + `","count":1,"created_by":"rules_fold","id":3,"task":4,"text":"by hand"}]`
	if got := list(founder); got != want {
		t.Errorf("the founder's rules:\n got %s\nwant %s", got, want)
	}
	if got := list(worker); got != `[{"agent":"`+worker+`","count":1,"created_by":"`+worker+`","id":4,"text":"Run the tests first."}]` {
		t.Errorf("an agent's own lesson: %s", got)
	}
}

// An agent keeps a lesson on a task its temp owns or holds, an idle temp included, and a lesson about the founder without a task.
func TestALessonOnItsTempsTaskOrOnNoTask(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/temp", "gp/other")
	worker, temp, other := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/temp"), teamtest.Key(t, home, "gp/other")
	founder, err := addr.OwnerOf(d, worker)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, d, fmt.Sprintf("UPDATE agents SET hired_from = %q WHERE 'a' || id = %q", worker, temp))
	exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'the temp''s', %q, 'gp', 1)", temp))
	exec(t, d, fmt.Sprintf("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 1, %q, 'in Korean, please', 1)", founder))
	as := lessonCaller(t, d)
	if r := as(worker, "lesson.add", `"text":"say what is left out","task":1,`); errText(r) != "" {
		t.Fatalf("on the idle temp's task: %v", r)
	}
	if got := errText(as(other, "lesson.add", `"text":"x","task":1,`)); !strings.Contains(got, "not your task") {
		t.Errorf("another agent's temp's task: %q", got)
	}
	if r := as(worker, "lesson.add", `"text":"write in Korean","about":"founder","said":7,`); errText(r) != "" {
		t.Fatalf("no task, the founder's words cited: %v", r)
	}
	if got := errText(as(worker, "lesson.add", `"text":"x","task":0,`)); !strings.Contains(got, "task is a task number") {
		t.Errorf("task 0: %q", got)
	}
	if got := errText(as(worker, "lesson.add", `"text":"x",`)); !strings.Contains(got, "task") {
		t.Errorf("an own lesson with no task: %q", got)
	}
}

// A lesson a person's seat keeps is its own, so only that person's seat reads it; a temp's is still its agent's.
func TestAPersonsSeatKeepsItsOwnLessons(t *testing.T) {
	home := t.TempDir()
	d := teamtest.Seed(t, home, "gp", "gp/worker", "gp/temp")
	worker, temp := teamtest.Key(t, home, "gp/worker"), teamtest.Key(t, home, "gp/temp")
	exec(t, d, fmt.Sprintf("UPDATE agents SET hired_from = %q WHERE 'a' || id = %q", worker, temp))
	exec(t, d, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	kims, err := team.SeatFor(d, worker, "p2", 1)
	if err != nil {
		t.Fatal(err)
	}
	exec(t, d, fmt.Sprintf("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(1, 'Kim''s', %q, 'p2', 1), (2, 'the temp''s', %q, 'gp', 1)", kims, temp))
	as := lessonCaller(t, d)
	for _, add := range []struct{ by, params string }{{kims, `"text":"name the file in each reply","task":1,`}, {temp, `"text":"say what is left out","task":2,`}} {
		if r := as(add.by, "lesson.add", add.params); errText(r) != "" {
			t.Fatalf("%s's lesson: %v", add.by, r)
		}
	}
	list := func(whose string) []string {
		t.Helper()
		var texts []string
		for _, it := range as("", "lessons.list", fmt.Sprintf(`"agent":%q,`, whose))["result"].(map[string]any)["items"].([]any) {
			texts = append(texts, it.(map[string]any)["text"].(string))
		}
		return texts
	}
	if got := fmt.Sprint(list(kims)); got != "[name the file in each reply]" {
		t.Errorf("Kim's seat's lessons: %s", got)
	}
	for _, whose := range []string{worker, temp} {
		if got := fmt.Sprint(list(whose)); got != "[say what is left out]" {
			t.Errorf("%s's lessons: %s", whose, got)
		}
	}
}
