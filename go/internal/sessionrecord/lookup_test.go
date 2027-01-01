package sessionrecord

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestUnreadableOwnRecordDoesNotYieldAnOlderIdleSession(t *testing.T) {
	dir, folder := t.TempDir(), t.TempDir()
	child := exec.Command("sleep", "30")
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = child.Process.Kill(); _ = child.Wait() })
	write := func(pid int, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d.json", pid)), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(os.Getpid(), fmt.Sprintf(`{"cwd":%q,"sessionId":"old","status":"idle","updatedAt":1}`, folder))
	write(child.Process.Pid, `{`)
	if _, found := Find(dir, folder, func(int) bool { return true }); found != Unknown {
		t.Fatalf("own incomplete record: %v", found)
	}
	if rec, found := Find(dir, folder, func(pid int) bool { return pid == os.Getpid() }); found != Found || rec.SessionID != "old" {
		t.Fatalf("unrelated incomplete record: %+v %v", rec, found)
	}
}
