package usage

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/sqltext"
)

// callDay is the day of callLine, and its start.
const callDay = 1791460800 - 1791460800%86400

func days(t *testing.T, q db.Q) string {
	t.Helper()
	const query sqltext.SQL = "SELECT COALESCE(group_concat(day || ' ' || model || ' x' || calls || ' out=' || out || ' usd=' || COALESCE(reported_usd, '-'), '; '), '') " +
		"FROM (SELECT * FROM @store.token_days ORDER BY day, model)"
	var got string
	// p_7031 is the store of p1, the accounts' owner
	if err := q.QueryRow(string(sqltext.ReplaceAll(query, "@store", "p_7031"))).Scan(&got); err != nil {
		t.Fatal(err)
	}
	return got
}

func prunePast(t *testing.T, e *Env, q db.Q) int64 {
	t.Helper()
	e.Now = func() float64 { return float64(callDay + (TokenRetentionDays+2)*86400) }
	n, err := e.PruneTokens(q.(*sql.DB))
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestADayIsSummedBeforeItsCallsAreDeleted(t *testing.T) {
	e, q, _ := burnEnv(t)
	usd := func(v float64) *float64 { return &v } // what the session has reported so far
	first := Call{Session: "s", Req: "r1", TS: callDay + 10, Model: "m", Tokens: Tokens{Out: 6}, ReportedUSD: usd(1)}
	second := Call{Session: "s", Req: "r2", TS: callDay + 20, Model: "m", Tokens: Tokens{Out: 4}, ReportedUSD: usd(3)}
	if err := e.SaveCalls(q, "a", "", []Call{first, second}); err != nil {
		t.Fatal(err)
	}
	if n := prunePast(t, e, q); n != 2 {
		t.Fatalf("%d", n)
	}
	want := fmt.Sprintf("%d m x2 out=10 usd=3.0", callDay)
	if got := days(t, q); got != want {
		t.Fatalf("%q, want %q", got, want)
	}

	// A call filed late joins its day; one already summed, read again, is not counted twice, nor are its dollars.
	late := Call{Session: "s", Req: "r3", TS: callDay + 30, Model: "m", Tokens: Tokens{Out: 1}, ReportedUSD: usd(3.5)}
	if err := e.SaveCalls(q, "a", "", []Call{first, second, late}); err != nil {
		t.Fatal(err)
	}
	if n := prunePast(t, e, q); n != 1 {
		t.Fatalf("only the late call was filed: %d", n)
	}
	want = fmt.Sprintf("%d m x3 out=11 usd=3.5", callDay)
	if got := days(t, q); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}

// A daemon off past the retention reads its calls already old: they are summed in the tick that files them, and a copy of the transcript
// read later (an account move) adds nothing.
func TestCallsReadAfterTheRetentionAreSummedOnce(t *testing.T) {
	e, q, dir := tokenEnv(t)
	lines := callLine + "\n" + strings.Replace(callLine, `"r1"`, `"r2"`, 1) + "\n"
	for i, name := range []string{"s.jsonl", "copy.jsonl"} {
		path := filepath.Join(dir, name)
		if err := os.WriteFile(path, []byte(lines), 0o644); err != nil {
			t.Fatal(err)
		}
		e.Now = func() float64 { return float64(callDay) } // the file is recent to the reader
		if _, err := e.IngestTokens(q, "a", BytesPerTick); err != nil {
			t.Fatal(err)
		}
		if n, want := prunePast(t, e, q), int64(2-2*i); n != want {
			t.Fatalf("%s: moved %d, want %d", name, n, want)
		}
	}
	if got, want := days(t, q), fmt.Sprintf("%d claude-opus-5-5 x2 out=12 usd=-", callDay); got != want {
		t.Fatalf("%q, want %q", got, want)
	}
}
