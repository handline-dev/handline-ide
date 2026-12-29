package usage

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
)

// The ranking in points of the week: the plan's size does not decide it, so a large plan's gap does not lead for its size.

// morning is the accounts of a morning burst: three Pros and an Ultra with no 5-hour window, at their measured factors, an opus agent
// spending $0.22 a minute and a fresh start reading 60k tokens again.
func morning(t *testing.T, q db.Q, home string, now int64) []string {
	t.Helper()
	const minute, hour = 60, 3600
	writeStatus(t, home, "caricat", windows(now, 2, now+31*minute, 46, now+41*hour))
	writeStatus(t, home, "piotee", windows(now, 0, now+91*minute, 43, now+72*hour))
	writeStatus(t, home, "makeit", windows(now, 0, now+221*minute, 32, now+96*hour))
	writeStatus(t, home, "eha", map[string]any{"collected_at": now, "windows": []any{
		map[string]any{"minutes": 300, "used_percent": nil, "resets_at": nil, "observed_at": now},
		map[string]any{"minutes": 10080, "used_percent": 20, "resets_at": now + 122*hour, "observed_at": now}}})
	pro := AccountFactors{Short: Factor{USDPerPct: 0.2, Source: FactorOwn}, Long: Factor{USDPerPct: 2.38, Source: FactorOwn}}
	ultra := AccountFactors{Short: Factor{USDPerPct: 2, Source: FactorPooled}, Long: Factor{USDPerPct: 21.2, Source: FactorOwn}}
	seedCosts(t, q, 0.22, MinSamples, map[string]AccountFactors{"caricat": pro, "piotee": pro, "makeit": pro, "eha": ultra})
	for i := range MinSamples {
		tokenCall(t, q, "old", fmt.Sprintf("s%d", i), now-3600, 0, 60000, 0)
	}
	return []string{"caricat", "piotee", "makeit", "eha"}
}

// working puts agent on acct as working there: its turn began moments ago.
func working(t *testing.T, q db.Q, now int64, agent, acct string) {
	t.Helper()
	setAgent(t, q, agent, "RUNNING", acct)
	event(t, q, now-10, agent, "UserPromptSubmit", "")
}

func pickFor(t *testing.T, e *Env, q db.Q, names []string, agent string) (string, map[string]string) {
	t.Helper()
	loads, err := e.ReadAll(q, agent)
	if err != nil {
		t.Fatal(err)
	}
	picked, reasons, err := e.Pick(q, PickOpts{Candidates: names, Load: loads, Agent: agent})
	if err != nil || picked == "" {
		t.Fatalf("picked %q (%v) %v", picked, err, reasons)
	}
	why := map[string]string{}
	for _, r := range reasons {
		why[r.Account] = r.Why
	}
	return picked, why
}

func TestTheMorningBurstGoesToTheUltraWhoseWeekNeedsTheMostWorkAndOneToEachPro(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	names := morning(t, q, home, now)
	placed := map[string]int{}
	var first map[string]string
	for i := range 12 {
		now = clock + int64(i)*35
		agent := fmt.Sprintf("n%d", i)
		picked, why := pickFor(t, e, q, names, agent)
		if i == 0 {
			first = why
		}
		placed[picked]++
		event(t, q, now, agent, "wake_reserved", picked)
		setAgent(t, q, agent, "IDLE", picked)
		event(t, q, now+1, agent, "UserPromptSubmit", "")
		tokenCall(t, q, agent, agent, now+30, 0, 60000, 1000)
		event(t, q, now+30, agent, "Stop", "")
	}
	// eha's 80 points over 122 hours want 0.7 a point an hour, caricat's 54 over 41 hours 1.3: an agent uses 5.5 of a Pro's week an hour, 0.6 of the Ultra's.
	if placed["caricat"] != 1 || placed["makeit"] != 1 || placed["piotee"] != 1 || placed["eha"] != 9 {
		t.Fatalf("placed %v", placed)
	}
	if !strings.Contains(first["eha"], "week gap 0.7 pt/h") || !strings.Contains(first["caricat"], "week gap 1.3 pt/h") {
		t.Fatalf("the reasons name the gap: %v", first)
	}
}

func TestAWallMoveOffAProLandsOnTheUltraOnceTheOtherProsGapsAreUsed(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	names := morning(t, q, home, now)
	writeStatus(t, home, "caricat", windows(now, 100, now+31*60, 46, now+41*3600))
	working(t, q, now, "u1", "eha") // eha's gap is under the empty Pros' now
	if picked, why := pickFor(t, e, q, names, "mover"); picked != "piotee" {
		t.Fatalf("an empty Pro's gap is still open: %q %v", picked, why)
	}
	working(t, q, now, "p1", "piotee")
	working(t, q, now, "m1", "makeit")
	if picked, why := pickFor(t, e, q, names, "mover"); picked != "eha" || !strings.HasSuffix(why["eha"], "<- picked") {
		t.Fatalf("with the Pros' gaps used: %q %v", picked, why)
	}
	working(t, q, now, "u2", "eha") // no gap is open anywhere: eha, with no 5-hour window, lasts longest
	if picked, why := pickFor(t, e, q, names, "mover"); picked != "eha" || !strings.Contains(why["eha"], "no week gap left, so the longest runway") {
		t.Fatalf("with no gap open: %q %v", picked, why)
	}
}

func TestAnAccountNoAgentHoldsWhoseWeekWouldLapseIsPickedAheadOfALargerGap(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	names := morning(t, q, home, now)
	// eha has the largest gap; the Pros hold nothing. With eha taken, each empty Pro goes first, then the dollar gap.
	for _, a := range names[:3] {
		working(t, q, now, "h-"+a, a)
	}
	// One holder on each Pro: the larger gap, eha's, decides again.
	if picked, why := pickFor(t, e, q, names, "mover"); picked != "eha" {
		t.Fatalf("held everywhere but eha, which is starved and largest: %q %v", picked, why)
	}
	working(t, q, now, "h-eha", "eha")
	if picked, why := pickFor(t, e, q, names, "mover"); picked != "eha" || strings.Contains(why["eha"], "would lapse") {
		t.Fatalf("one holder each: the dollar gap decides: %q %v", picked, why)
	}
	// An agent between turns still holds: a closed gap of its account stays held.
	setAgent(t, q, "h-eha", "IDLE", "eha")
	if picked, _ := pickFor(t, e, q, names, "mover"); picked != "eha" {
		t.Fatalf("an idle holder still counts: %q", picked)
	}
	// Free caricat: it is starved and, though its gap is the smallest, goes first.
	setAgent(t, q, "h-caricat", "IDLE", "")
	if err := db.SetAccount(q, "h-caricat", "", ""); err != nil {
		t.Fatal(err)
	}
	picked, why := pickFor(t, e, q, names, "mover")
	if picked != "caricat" || !strings.Contains(why["caricat"], "no agent on it and its week would lapse <- picked") {
		t.Fatalf("a starved account goes first: %q %v", picked, why)
	}
	// An account that does not fit does not jump the queue.
	writeStatus(t, home, "caricat", windows(now, 100, now+31*60, 46, now+41*3600))
	if picked, why := pickFor(t, e, q, names, "mover"); picked == "caricat" {
		t.Fatalf("an unfit starved account is passed over: %q %v", picked, why)
	}
}
