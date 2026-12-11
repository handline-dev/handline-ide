package reads

import (
	"maps"
	"testing"

	"github.com/handline/handline/go/accounts/usage"
)

// Only the week's samples count, and each read adds what was written since: a fall, a correction, and the reset that was due.
func TestEarlyResetsAreFoundAsSamplesCome(t *testing.T) {
	t.Parallel()
	q := testEnv(t).DB
	now := int64(1_800_000_000) // a whole minute
	reset := now + 86400
	add := func(ts int64, used, resets int64) {
		t.Helper()
		if _, err := q.Exec(`INSERT INTO usage_samples(account, ts, exists_, windows) VALUES('a',?,1,
			json_array(json_object('minutes',10080,'used_percent',?,'resets_at',?)))`, ts, used, resets); err != nil {
			t.Fatal(err)
		}
	}
	var c EarlyResets
	is := func(why string, want map[string]usage.EarlyReset) {
		t.Helper()
		if got, err := c.Latest(q, now); err != nil || !maps.Equal(got, want) {
			t.Fatalf("%s: %v %v, want %v", why, got, err, want)
		}
	}
	add(now-9*86400, 90, reset)
	add(now-8*86400, 0, reset)
	add(now-5*86400, 60, reset)
	add(now-4*86400, 57, reset)
	is("an older week's, and a correction", nil)
	add(now-3*86400, 0, reset-1)
	at := map[string]usage.EarlyReset{"a": {At: now - 3*86400, Reset: reset}}
	is("early", at)
	add(now, 80, reset)
	is("used since", at)
	add(reset-600, 0, reset+usage.WeekS)
	is("the one that was due, a little early", at)
}
