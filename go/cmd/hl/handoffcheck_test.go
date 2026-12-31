package main

import (
	"encoding/json"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

func commitRepo(t *testing.T, dir string) {
	t.Helper()
	for _, args := range [][]string{{"init", "-q"}, {"-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "x"}} {
		if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %s: %v", args, out, err)
		}
	}
}

func TestHandoffRunsTheWorkspacesCheckFirst(t *testing.T) {
	for _, c := range []struct {
		name, command, says string
		handed              bool
	}{
		{"no rule", "", "", true},
		{"a pass", `test -n "$HANDLINE_HANDOFF_TIP"`, "", true},
		{"a failure", "echo boom; exit 1", "boom", false},
		{"could not run", "./no-such-script", "goes on unchecked", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			commitRepo(t, r.root)
			reply, _ := json.Marshal(map[string]string{"command": c.command})
			calls := r.daemon(map[string]string{"land.handoff": string(reply), "task.handoff": `{"said":"handed"}`})
			out, _, code := r.run(asAgent, "task", "handoff", "T3", "lander", "take it")
			handed := slices.ContainsFunc(sent(calls()), func(s string) bool { return strings.HasPrefix(s, "task.handoff ") })
			if handed != c.handed || (code == 0) != c.handed || !strings.Contains(out, c.says) {
				t.Errorf("handed %v (exit %d): %s", handed, code, out)
			}
		})
	}
}

func TestAHandoffCheckPastItsLimitLetsTheHandoffThrough(t *testing.T) {
	dir := t.TempDir()
	commitRepo(t, dir)
	t.Chdir(dir)
	began := time.Now()
	pass, say := runHandoffCheck("echo merge took 1s; sleep 30 & wait", "", time.Second)
	if !pass || !strings.Contains(say, "ran past") || !strings.HasSuffix(say, "merge took 1s") || time.Since(began) > 4*time.Second {
		t.Errorf("%v after %s: %s", pass, time.Since(began), say)
	}
}
