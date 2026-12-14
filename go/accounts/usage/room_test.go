package usage

import (
	"fmt"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
)

// The room check of a placement: who works on an account, at what cost, with the starts its reading cannot show yet.

// opusEnv is an Env on home at *now whose agents all run opus.
func opusEnv(home string, now *int64) *Env {
	e := testEnv(home, 0)
	e.Now = func() float64 { return float64(*now) }
	e.AgentConfig = func(string) (team.Config, error) { return team.Config{"model": "opus"}, nil }
	return e
}

// windows is a status file read at at: the 5-hour window (omitted when shortReset is 0) and the week.
func windows(at int64, short int, shortReset int64, week int, weekReset int64) map[string]any {
	var ws []any
	if shortReset != 0 {
		ws = append(ws, map[string]any{"minutes": 300, "used_percent": short, "resets_at": shortReset, "observed_at": at})
	}
	ws = append(ws, map[string]any{"minutes": 10080, "used_percent": week, "resets_at": weekReset, "observed_at": at})
	return map[string]any{"collected_at": at, "windows": ws}
}

// tokenCall files one call; out tokens of opus cost $25 a million.
func tokenCall(t *testing.T, q db.Q, agent, session string, ts int64, side int, ctx, out int64) {
	t.Helper()
	if _, err := q.Exec("INSERT INTO token_calls(account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, agent) "+
		"VALUES('x', ?, ?, ?, 'opus', '', ?, 0, 0, ?, ?, 0, ?)", session, fmt.Sprintf("%s-%d-%d", session, ts, side), ts, side, ctx, out, agent); err != nil {
		t.Fatal(err)
	}
}

func TestTheMorningBurstPutsNoMoreOnTheNearlyResetProThanItsWindowCarries(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	const minute = 60
	writeStatus(t, home, "caricat", windows(now, 2, now+31*minute, 46, now+41*3600+30*minute))
	writeStatus(t, home, "piotee", windows(now, 0, now+91*minute, 43, now+3*86400))
	writeStatus(t, home, "makeit", windows(now, 0, now+221*minute, 32, now+4*86400))
	writeStatus(t, home, "eha", windows(now, 0, 0, 20, now+5*86400))
	// An opus agent costs 0.67 points a minute of a Pro's 5-hour window, a Max's fifth of that; a fresh start reads 60k tokens again.
	pro, max5 := Factor{USDPerPct: 1, Source: FactorOwn}, Factor{USDPerPct: 5, Source: FactorOwn}
	seedCosts(t, q, 0.67, MinSamples, map[string]AccountFactors{"caricat": {Short: pro}, "piotee": {Short: pro}, "makeit": {Short: pro},
		"eha": {Short: max5}})
	for i := range MinSamples {
		tokenCall(t, q, "old", fmt.Sprintf("s%d", i), now-3600, 0, 60000, 0)
	}
	names := []string{"caricat", "piotee", "makeit", "eha"}
	placed := map[string]int{}
	for i := range 12 {
		now = clock + int64(i)*35 // 12 starts in 7 minutes, on the readings of the first
		agent := fmt.Sprintf("n%d", i)
		loads, err := e.ReadAll(q, agent)
		if err != nil {
			t.Fatal(err)
		}
		picked, reasons, err := e.Pick(q, PickOpts{Candidates: names, Load: loads, Agent: agent})
		if err != nil || picked == "" {
			t.Fatalf("start %d: picked %q (%v) %v", i, picked, err, reasons)
		}
		placed[picked]++
		event(t, q, now, agent, "wake_reserved", picked)
		// Each wake is a short turn that has ended by the next start: no longer mid-turn, it still works on the account.
		setAgent(t, q, agent, "IDLE", picked)
		event(t, q, now+1, agent, "UserPromptSubmit", "")
		tokenCall(t, q, agent, agent, now+30, 0, 60000, 1000)
		event(t, q, now+30, agent, "Stop", "")
	}
	// 88 points to the 90% line, less 0.6 a start, at 0.67 a minute an agent: four or five last half an hour, the reset 31 minutes
	// away starting it again for the later ones.
	if placed["caricat"] == 0 || placed["caricat"] > 5 {
		t.Fatalf("caricat took %d: %v", placed["caricat"], placed)
	}
}

func TestAnEmptyProFarFromItsResetTakesAnOpusAgent(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	writeStatus(t, home, "makeit", windows(now, 0, now+204*60, 32, now+4*86400))
	seedCosts(t, q, 0.67, MinSamples, map[string]AccountFactors{"makeit": {Short: Factor{USDPerPct: 1, Source: FactorOwn}}})
	loads, err := e.ReadAll(q, "n")
	if err != nil {
		t.Fatal(err)
	}
	picked, reasons, _ := e.Pick(q, PickOpts{Candidates: []string{"makeit"}, Load: loads, Agent: "n"})
	if picked != "makeit" || strings.Contains(reasons[0].Why, "start is worth") {
		t.Fatalf("picked %q: %v", picked, reasons)
	}
}

func TestAnAgentWorksOnAnAccountWhileItsTurnOrItsCallsAreRecent(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	setAgent(t, q, "stuck", "RUNNING", "a") // at a permission prompt: its turn and its last call are older than the window
	event(t, q, now-RecentTurnDefault-60, "stuck", "UserPromptSubmit", "")
	tokenCall(t, q, "stuck", "s1", now-RecentTurnDefault-30, 0, 1000, 10)
	setAgent(t, q, "ended", "IDLE", "a") // its turn ended moments ago
	tokenCall(t, q, "ended", "s2", now-100, 0, 1000, 10)
	setAgent(t, q, "begun", "RUNNING", "a") // its turn began, no call filed yet
	event(t, q, now-20, "begun", "UserPromptSubmit", "")
	setAgent(t, q, "away", "IDLE", "a")
	tokenCall(t, q, "away", "s3", now-RecentTurnDefault-1, 0, 1000, 10)
	working := func() []string {
		by, err := e.WorkingByAccount(q)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, w := range by["a"] {
			out = append(out, w.Agent)
		}
		return out
	}
	if got := working(); strings.Join(got, ",") != "ended,begun" && strings.Join(got, ",") != "begun,ended" {
		t.Fatalf("%v", got)
	}
	writeConfig(t, home, map[string]any{RecentTurnKey: StaleAfterS})
	if got := working(); len(got) != 4 {
		t.Fatalf("a longer window counts all four: %v", got)
	}
	if got := RecentTurnOf(Config{RecentTurnKey: StaleAfterS + 1}); got != RecentTurnDefault {
		t.Fatalf("a window past the stale age reads %d, not the default", got)
	}
}

func TestStartsAfterTheReadingCountAtTheContextTheyReadAgain(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	writeStatus(t, home, "a", windows(now-120, 10, now+3600, 10, now+86400))
	seedCosts(t, q, 0.67, MinSamples, map[string]AccountFactors{"a": {Short: Factor{USDPerPct: 1, Source: FactorOwn}}})
	tokenCall(t, q, "r", "big", now-7200, 0, 150000, 10)
	for _, a := range []string{"before", "fresh", "r"} {
		setAgent(t, q, a, "RUNNING", "a")
		event(t, q, now-10, a, "UserPromptSubmit", "")
	}
	event(t, q, now-200, "before", "wake_reserved", "a") // in the reading already
	setAgent(t, q, "failed", "IDLE", "a") // works there by its recent call, but its wake failed: no start
	tokenCall(t, q, "failed", "f", now-150, 0, 1000, 10)
	event(t, q, now-60, "failed", "wake_reserved", "a")
	event(t, q, now-55, "failed", "wake_failed", "")
	event(t, q, now-60, "fresh", "wake_reserved", "a")
	event(t, q, now-60, "r", "wake_reserved", "a")
	for i, source := range []string{"resume", "compact"} { // the start's own SessionStart, not a later compaction's
		if _, err := q.Exec("INSERT INTO events(ts, agent, kind, payload) VALUES(?, 'r', 'SessionStart', ?)", now-50+int64(i),
			`{"source": "`+source+`", "session_id": "big"}`); err != nil {
			t.Fatal(err)
		}
	}
	loads, err := e.ReadAll(q, "")
	if err != nil {
		t.Fatal(err)
	}
	// Written to the hour cache at $10 a million: the fresh start's 40k is $0.40, the resume of a 150k context $1.50, a point a dollar.
	if got := loads["a"].Starts; got < 1.899 || got > 1.901 {
		t.Fatalf("starts %v", got)
	}
}

func TestAnAgentWithAHighPaceOfItsOwnSubagentsIncludedIsRefusedWhereATypicalOneFits(t *testing.T) {
	q := openDB(t)
	home := t.TempDir()
	now := clock
	e := opusEnv(home, &now)
	writeStatus(t, home, "a", windows(now, 40, now+4*3600, 10, now+4*86400))
	putMeta(t, q, factorMeta, map[string]any{"at": 1, "accounts": map[string]AccountFactors{"a": {Short: Factor{USDPerPct: 1, Source: FactorOwn}}}})
	// Stretches of 10 minutes with a call a minute: cool's cost $0.67 a minute; hot's own calls $0.10 and its subagents' $2.50.
	stretches := func(n int, each func(ts int64)) {
		for s := range n {
			start := now - 3*3600 + int64(s)*1800
			for c := range 11 {
				each(start + int64(c)*60)
			}
		}
	}
	stretches(7, func(ts int64) { tokenCall(t, q, "cool", "c", ts, 0, 1000, 26800) })
	stretches(5, func(ts int64) {
		tokenCall(t, q, "hot", "h", ts, 0, 1000, 4000)
		tokenCall(t, q, "hot", "h", ts, 1, 1000, 100000)
	})
	const force = true
	if err := e.RefreshDollarPace(q, now, force); err != nil {
		t.Fatal(err)
	}
	why := func(agent string) string {
		loads, err := e.ReadAll(q, agent)
		if err != nil {
			t.Fatal(err)
		}
		_, reasons, _ := e.Pick(q, PickOpts{Candidates: []string{"a"}, Load: loads, Agent: agent})
		return reasons[0].Why
	}
	// 50 points to the line: a typical opus agent at 0.67 a minute lasts 74 minutes, hot at its own 2.6 about 19.
	if got := why("new"); strings.Contains(got, "start is worth") {
		t.Fatalf("a typical agent fits: %q", got)
	}
	if got := why("hot"); !strings.Contains(got, "start is worth") {
		t.Fatalf("hot does not: %q", got)
	}
	if c, _ := e.LoadCosts(q); c != nil {
		if _, src, _ := c.USDPerMin("hot"); src != "own pace" {
			t.Fatalf("hot is priced by %q", src)
		}
	}
}
