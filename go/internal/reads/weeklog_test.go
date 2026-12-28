package reads

import (
	"testing"

	"github.com/handline/handline/go/accounts/usage"
)

// Only the week's samples count, and each read adds what was written since: the rises, and the last reading.
func TestTheWeeksUseIsReadAsSamplesCome(t *testing.T) {
	t.Parallel()
	q := testEnv(t).DB
	now := int64(1_800_000_000) // a whole minute
	reset := now + 86400
	add := func(ts int64, used int64) {
		t.Helper()
		if _, err := q.Exec(`INSERT INTO p_7031.usage_samples(account, ts, windows) VALUES('a',?,
			json_array(json_object('minutes',10080,'used_percent',?,'resets_at',?)))`, ts, used, reset); err != nil {
			t.Fatal(err)
		}
	}
	var l WeekLog
	is := func(why string, perDay, unused float64) {
		t.Helper()
		use, err := l.At(q, now)
		if err != nil {
			t.Fatal(err)
		}
		p := usage.PoolOf(use, []string{"a"}, now, nil, nil, usage.WeekWeights{"a": 100})
		if f := p.Weeks["a"].Forecast; round(p.PerDay, 4) != perDay || f == nil || round(f.Unused, 4) != unused {
			t.Fatalf("%s: $%v a day, forecast %+v", why, p.PerDay, f)
		}
	}
	add(now-9*86400, 0)
	add(now-5*86400, 10)
	add(now-2*86400, 34)
	add(now-60, 40)
	is("30 points in three days", 10, 50)
	add(now, 46)
	is("6 more", 12, 42)
}

// Pruning every sample restarts the ids, and the log reads the new samples from the start.
func TestTheWeeksUseSurvivesPruningEveryRow(t *testing.T) {
	t.Parallel()
	q := testEnv(t).DB
	now := int64(1_800_000_000)
	add := func(ts, used int64) {
		t.Helper()
		if _, err := q.Exec(`INSERT INTO p_7031.usage_samples(account, ts, windows) VALUES('a',?,
			json_array(json_object('minutes',10080,'used_percent',?,'resets_at',?)))`, ts, used, now+86400); err != nil {
			t.Fatal(err)
		}
	}
	for i := int64(0); i < 5; i++ {
		add(now-6*86400+i*60, i*2)
	}
	var l WeekLog
	if _, err := l.At(q, now); err != nil {
		t.Fatal(err)
	}
	if _, err := q.Exec(`DELETE FROM p_7031.usage_samples`); err != nil {
		t.Fatal(err)
	}
	add(now-3*86400, 0)
	add(now-2*86400, 30)
	use, err := l.At(q, now)
	if err != nil {
		t.Fatal(err)
	}
	var fresh WeekLog
	want, err := fresh.At(q, now)
	if err != nil {
		t.Fatal(err)
	}
	pool := func(u usage.WeekUse) usage.Pool {
		return usage.PoolOf(u, []string{"a"}, now, nil, nil, usage.WeekWeights{"a": 100})
	}
	if got, exp := pool(use), pool(want); round(got.PerDay, 4) != round(exp.PerDay, 4) || round(got.PerDay, 4) == 0 {
		t.Fatalf("after pruning: $%v a day, a fresh read gives $%v", got.PerDay, exp.PerDay)
	}
}
