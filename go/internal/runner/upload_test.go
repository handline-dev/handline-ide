package runner

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/protocol/rpc"
)

// An agent on a runner names a file on the runner's disk: it goes up to the master first, and the call carries the path it has there.
func TestUploadNamedSendsFilesUnderTheAgentsPlacesAndRewritesThePaths(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, "a.png"), []byte("png"), 0o600); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	link := forwardTestLink(t, func(_ *rpc.Conn, params map[string]any) (any, error) {
		files, err := homefiles.FromWire(params["files"])
		if err != nil {
			return nil, err
		}
		for _, f := range files {
			got[f.Path] = string(f.Data)
		}
		return map[string]any{"accepted": true, "dir": "/master/up"}, nil
	})
	r := &Runner{sessions: map[string]session{"agent": {Folder: folder}}}
	out, err := r.uploadNamed(link, "agent", "task.comment.add", map[string]any{"text": "x", "files": []any{filepath.Join(folder, "a.png")}})
	if err != nil {
		t.Fatal(err)
	}
	paths, _ := out["files"].([]any)
	if len(paths) != 1 || !strings.HasPrefix(paths[0].(string), "/master/up/") || filepath.Base(paths[0].(string)) != "a.png" {
		t.Fatalf("paths = %v", out["files"])
	}
	if len(got) != 1 {
		t.Fatalf("uploaded %v", got)
	}
	for _, data := range got {
		if data != "png" {
			t.Fatalf("data %q", data)
		}
	}
	done := map[string]any{"shots": []any{filepath.Join(folder, "a.png")}, "answers": []any{map[string]any{"n": 1, "picture": filepath.Join(folder, "a.png")}}}
	again, err := r.uploadNamed(link, "agent", "task.done", done)
	if err != nil {
		t.Fatal(err)
	}
	// the same content goes to the same path, so a call sent again reads as the same call, and an answer names it there
	if shot := again["shots"].([]any)[0]; shot != paths[0] || again["answers"].([]any)[0].(map[string]any)["picture"] != shot {
		t.Fatalf("done: %v", again)
	}
	if _, err := r.uploadNamed(link, "agent", "task.comment.add", map[string]any{"files": []any{"/etc/hosts"}}); err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("a file outside the agent's places went up: %v", err)
	}
	same, err := r.uploadNamed(link, "agent", "task.new", map[string]any{"files": []any{"/etc/hosts"}})
	if err != nil || same["files"].([]any)[0] != "/etc/hosts" {
		t.Fatalf("a call that names no files of its own was changed: %v %v", same, err)
	}
}
