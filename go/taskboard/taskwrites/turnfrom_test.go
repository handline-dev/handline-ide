package taskwrites

import (
	"database/sql"
	"fmt"
	"strings"
	"testing"
	"time"
)

func turnFrom(t *testing.T, d *sql.DB) (from sql.NullInt64, since int64) {
	t.Helper()
	if err := d.QueryRow("SELECT from_at, since FROM task_turns WHERE task_id = 1").Scan(&from, &since); err != nil {
		t.Fatal(err)
	}
	return from, since
}

func TestPersonTurnKeepsTakeover(t *testing.T) {
	d, run := laterEnv(t)
	exec(t, d, "UPDATE tasks SET run_as = 'p1' WHERE id = 1")
	okSaid(t, run("worker", "ask", "task.comment.add", `,"text":"look","turn":"human"`))
	okSaid(t, run("human", "answer", "task.comment.add", `,"text":"done"`))
	if count(t, d, "SELECT COUNT(*) FROM tasks WHERE id = 1 AND run_as = 'p1'") != 1 {
		t.Fatal("a turn lost the takeover")
	}
}

// An agent dates its ask: a day is 09:00 on this machine's clock, a time is that time, and the founder's comment passes it before the day.
func TestAnAskDatedFromADay(t *testing.T) {
	t.Parallel()
	day := time.Now().AddDate(0, 0, 3)
	at := func(h, m int) int64 {
		return time.Date(day.Year(), day.Month(), day.Day(), h, m, 0, 0, time.Local).Unix()
	}
	half := time.Unix(at(14, 30), 0)
	for given, want := range map[string]int64{
		day.Format("2006-01-02"):        at(9, 0),
		half.Format("2006-01-02T15:04"): at(14, 30),
		half.Format("2006-01-02 15:04"): at(14, 30),
		half.UTC().Format(time.RFC3339): at(14, 30),
	} {
		d, run := laterEnv(t)
		said := okSaid(t, run("worker", "a", "task.comment.add", fmt.Sprintf(`,"text":"move the domain","turn":"human","from":%q`, given)))
		if from, _ := turnFrom(t, d); from.Int64 != want {
			t.Errorf("%s: from %v, want %d", given, from, want)
		}
		if !strings.Contains(said, "turn from "+time.Unix(want, 0).Format("2006-01-02 15:04")) {
			t.Errorf("%s: said %q", given, said)
		}
		okSaid(t, run("human", "h", "task.comment.add", `,"text":"moved it already"`))
		if n := count(t, d, "SELECT COUNT(*) FROM task_turns"); n != 0 {
			t.Errorf("%s: the founder's answer before the day left %d turns", given, n)
		}
	}
}

// Asking again before the day asks now, since now; with a day again it waits for that one.
func TestAskingAgainReplacesTheDay(t *testing.T) {
	t.Parallel()
	d, run := laterEnv(t)
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006-01-02") }
	okSaid(t, run("worker", "a", "task.comment.add", fmt.Sprintf(`,"text":"move it","turn":"human","from":%q`, day(3))))
	exec(t, d, "UPDATE task_turns SET since = 5")
	okSaid(t, run("worker", "b", "task.comment.add", `,"text":"it can go now","turn":"human"`))
	if from, since := turnFrom(t, d); from.Valid || since < time.Now().Unix()-60 {
		t.Fatalf("asked again with no day: from %v since %d", from, since)
	}
	okSaid(t, run("worker", "c", "task.comment.add", fmt.Sprintf(`,"text":"no, next week","turn":"human","from":%q`, day(7))))
	if from, _ := turnFrom(t, d); !from.Valid {
		t.Fatal("asked again with a day: none kept")
	}
}

// A day that has passed, one that does not read and one with no turn to a person are refused, with what to give for an outside wait.
func TestADayIsRefused(t *testing.T) {
	t.Parallel()
	d, run := laterEnv(t)
	for i, p := range []string{
		`"turn":"human","from":"2020-01-01"`, `"turn":"human","from":"soon"`, `"from":"2099-01-01"`, `"turn":"manager","from":"2099-01-01"`,
		`"later":"human","from":"2099-01-01"`,
	} {
		r := run("worker", fmt.Sprint("r", i), "task.comment.add", `,"text":"x",`+p)
		if r["error"] == nil || !strings.Contains(fmt.Sprint(r["error"]), "check again") {
			t.Errorf("%s: %v", p, r)
		}
	}
	if n := count(t, d, "SELECT COUNT(*) FROM task_comments") + count(t, d, "SELECT COUNT(*) FROM task_turns"); n != 0 {
		t.Fatalf("a refusal wrote %d rows", n)
	}
}
