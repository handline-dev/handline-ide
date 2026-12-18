package main

import "testing"

func TestASecretKeptForRunsOnlyIsMarked(t *testing.T) {
	runs := secretLine(map[string]any{"name": "ASC_KEY", "scope": "agent", "target": "ui", "runs_only": true, "set_at": "2026-12-18T00:00:00Z"})
	if runs != "ASC_KEY  agent ui  runs only  set 2026-12-18T00:00:00Z" {
		t.Errorf("runs-only line %q", runs)
	}
	session := secretLine(map[string]any{"name": "TOKEN", "scope": "all", "runs_only": false, "set_at": "2026-12-18T00:00:00Z"})
	if session != "TOKEN  all  set 2026-12-18T00:00:00Z" {
		t.Errorf("session line %q", session)
	}
}
