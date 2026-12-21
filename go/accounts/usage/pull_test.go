package usage

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

func writeTranscript(t *testing.T, home, acct, cwd, sid string, lines ...string) string {
	t.Helper()
	dir := filepath.Join(teamtest.AccountDir(t, home, acct), ".claude", "projects", notAlnum.ReplaceAllString(cwd, "-"))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, sid+".jsonl")
	text := ""
	for _, l := range lines {
		text += l + "\n"
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAPulledSnapshotIsTheLastRealTurnOfTheSessionsOwnTranscript(t *testing.T) {
	home := t.TempDir()
	turn := func(model string, in, cacheRead int) string {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "message": map[string]any{"model": model,
			"usage": map[string]any{"input_tokens": in, "cache_read_input_tokens": cacheRead, "service_tier": "standard"}}})
		return string(b)
	}
	writeTranscript(t, home, "alpha", "/w/a", "s1",
		turn("claude-opus-5-5", 100, 285_696),
		`{"type":"cost-state","totalCostUSD":1.5,"totalLinesAdded":7,"totalLinesRemoved":2}`,
		turn("<synthetic>", 0, 0),                 // an interrupt notice: not the session's context
		`{"type":"assistant","message":{"usage":`) // half-written by a turn under way
	snap := PullSnapshot(home, "a1", "/w/a", "", 50)
	if snap == nil || snap["account"] != "alpha" || snap["session_id"] != "s1" || snap["model_id"] != "claude-opus-5-5" ||
		snap["ctx_pct"] != 29 || snap["ctx_size"] != int64(1_000_000) || snap["cost_usd"] != 1.5 || snap["source"] != "pull" {
		t.Fatalf("%v", snap)
	}
	if used := snap["ctx_used"].(map[string]int64); len(used) != 2 || used["cache_read_input_tokens"] != 285_696 {
		t.Fatalf("only the four counts, those given: %v", used)
	}
	newer := writeTranscript(t, home, "beta", "/w/a", "s2", `{"type":"user","message":{"content":"hi"}}`) // another account, no turn yet
	later := time.Now().Add(time.Minute)
	if err := os.Chtimes(newer, later, later); err != nil {
		t.Fatal(err)
	}
	if snap := PullSnapshot(home, "a1", "/w/a", "", 50); snap["account"] != "beta" || snap["ctx_pct"] != 0 {
		t.Fatalf("the newest session, which has answered nothing, reads 0: %v", snap)
	}
	if snap := PullSnapshot(home, "a1", "/w/a", "s1", 50); snap["session_id"] != "s1" {
		t.Fatalf("a named session is that one: %v", snap)
	}
	if snap := PullSnapshot(home, "a1", "/w/a/apps/web", "s1", 50); snap["session_id"] != "s1" {
		t.Fatalf("a named session is found from a directory the agent cd'd into: %v", snap)
	}
	if PullSnapshot(home, "a1", "/w/a", "nope", 50) != nil || PullSnapshot(home, "a1", "/w/b", "", 50) != nil {
		t.Fatal("no transcript, no snapshot")
	}
	if !CollectSnapshot(home, "a1", "/w/a", "s1", time.Now().Unix()) {
		t.Fatal("not written")
	}
	if b, err := os.ReadFile(paths.AgentStatusFile(home, "a1")); err != nil || !json.Valid(b) {
		t.Fatalf("%s %v", b, err)
	}
	if CollectSnapshot(home, "a1", "/w/a", "s1-gone", time.Now().Unix()) != true {
		t.Fatal("a new session with no transcript yet replaces the last one's reading")
	}
	fresh := (&Env{Home: home}).ReadFile("alpha", paths.AgentStatusFile(home, "a1"))
	if fresh.SessionID != "s1-gone" || fresh.CtxUsed != nil || fresh.CtxPct != nil || fresh.Stale() {
		t.Fatalf("%+v", fresh)
	}
	if CollectSnapshot(home, "a1", "/w/a", "s1-gone", time.Now().Unix()) || CollectSnapshot(home, "a1", "/w/b", "", time.Now().Unix()) {
		t.Fatal("the same session, or none named, writes nothing")
	}
	for model, want := range map[string]int64{
		"claude-haiku-4-5-20251001": 200_000,
		"claude-fable-5-2":          1_000_000,
		"claude-mythos-5-2":         1_000_000,
		"gpt-5":                     0,
	} {
		if got := ContextWindow(model); got != want {
			t.Errorf("ContextWindow(%q) = %d, want %d", model, got, want)
		}
	}
}

func TestACodexSnapshotReadsTheLastCallOfTheNamedRollout(t *testing.T) {
	home := t.TempDir()
	account := teamtest.AccountDir(t, home, "alpha")
	day := filepath.Join(account, ".codex", "sessions", "2026", "12", "21")
	if err := os.MkdirAll(day, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(account, "vendor"), []byte("codex"), 0o644); err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/rollout-context.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(day, "rollout-2026-12-21T10-01-01-context-session.jsonl")
	if err := os.WriteFile(path, fixture, 0o644); err != nil {
		t.Fatal(err)
	}
	now := time.Now().Unix()
	for _, query := range []struct{ cwd, session string }{
		{"/w/codex", ""},
		{"/w/codex/subdir", "context-session"},
	} {
		snap := PullSnapshot(home, "agent", query.cwd, query.session, now)
		if snap["account"] != "alpha" || snap["session_id"] != "context-session" || snap["model_id"] != "gpt-6.2-sol" ||
			snap["ctx_used"] != int64(50_939) || snap["ctx_size"] != int64(475_000) || snap["ctx_pct"] != 11 {
			t.Fatalf("snapshot for %+v: %v", query, snap)
		}
	}
	if PullSnapshot(home, "agent", "/w/codex", "session", now) != nil {
		t.Fatal("a suffix of the session ID must not match")
	}
	if !CollectSnapshot(home, "agent", "/w/codex", "context-session", now) {
		t.Fatal("snapshot was not written")
	}
	status := (&Env{Home: home}).ReadForAgent("agent", "alpha")
	if used := status.TrustedCtxUsed(); used == nil || *used != 50_939 || status.CtxSize != 475_000 {
		t.Fatalf("status missing the rollout figures: %+v", status)
	}
}
