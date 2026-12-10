package filerw

import (
	"bytes"
	"encoding/base64"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/fileon"
)

func (r *rig) get(params map[string]any) map[string]any { return r.call("file.get", params) }

// whole reads a file through file.get chunk by chunk.
func (r *rig) whole(params map[string]any) (mime string, b []byte) {
	r.t.Helper()
	for off := 0; ; {
		params["offset"] = off
		res := result(r.t, r.get(params))
		data, err := base64.StdEncoding.DecodeString(res["data"].(string))
		if err != nil || res["offset"] != float64(off) {
			r.t.Fatalf("chunk at %d: %v", off, res)
		}
		mime, b, off = res["mime"].(string), append(b, data...), off+len(data)
		if res["done"] == true {
			if res["bytes"] != float64(len(b)) {
				r.t.Fatalf("%d bytes read of %v", len(b), res["bytes"])
			}
			return mime, b
		}
	}
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func picture(size int) []byte {
	b := append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, size)...)
	rand.New(rand.NewSource(1)).Read(b[8:])
	return b
}

func TestAPathOutsideTheWorkspaceFoldersIsRefusedForEveryMethod(t *testing.T) {
	r := newRig(t)
	outside := t.TempDir()
	must(t, os.WriteFile(outside+"/notes.md", []byte("outside"), 0o644))
	must(t, os.Symlink(outside, filepath.Join(r.wt, "out")))
	must(t, os.Symlink(outside+"/notes.md", filepath.Join(r.wt, "link.md")))
	for i, p := range []string{outside + "/notes.md", r.wt + "/out/notes.md", "out/notes.md", outside + "/new.md", "out/new.md"} {
		for _, method := range []string{"file.read", "file.get", "file.write"} {
			m := r.call(method, map[string]any{"agent": "alice", "path": p, "text": "x", "etag": "", "request_id": fmt.Sprint(method, i)})
			if g := refusal(m); g != "denied" || !strings.Contains(fmt.Sprint(m), "outside the workspace folders") {
				t.Errorf("%s %s: %v", method, p, m)
			}
		}
	}
	for _, method := range []string{"file.read", "file.get"} {
		if m := r.call(method, map[string]any{"agent": "alice", "path": "link.md"}); m["error"] == nil {
			t.Errorf("%s through a link to a file outside: %v", method, m)
		}
	}
	if b, _ := os.ReadFile(outside + "/notes.md"); string(b) != "outside" {
		t.Fatalf("written outside: %q", b)
	}
	if _, err := os.Stat(outside + "/new.md"); err == nil {
		t.Fatal("a file was made outside")
	}
}

func TestAFolderAddedToAWorkspaceOpensByItsPathAndItsLinks(t *testing.T) {
	r := newRig(t)
	added := t.TempDir() // under a linked folder on macOS (/var is /private/var): the real location decides
	r.folders = append(r.folders, added)
	must(t, os.WriteFile(added+"/notes.md", []byte("# notes\n"), 0o644))
	other := t.TempDir()
	must(t, os.Symlink(added, other+"/in"))
	for _, p := range []string{added + "/notes.md", other + "/in/notes.md"} {
		if res := result(t, r.call("file.read", map[string]any{"path": p})); res["text"] != "# notes\n" {
			t.Fatalf("%s: %v", p, res)
		}
	}
	result(t, r.call("file.write", map[string]any{"path": added + "/new.md", "text": "new", "etag": "", "request_id": "w"}))
	if b, _ := os.ReadFile(added + "/new.md"); string(b) != "new" {
		t.Fatalf("written: %q", b)
	}
	must(t, os.Mkdir(added+"/.claude", 0o755))
	if g := refusal(r.call("file.write", map[string]any{"path": added + "/.claude/x.md", "text": "x", "etag": "", "request_id": "c"})); g != "denied" {
		t.Fatalf("a write keeps its own deny list: %s", g)
	}
}

func TestAKeyOrEnvFileInsideAWorkspaceFolderIsRefused(t *testing.T) {
	r := newRig(t)
	for _, rel := range []string{".env", ".env.local", "app/.env.example", "server.pem", "tls.KEY", "cert.p12", "id_rsa", "id_rsa.pub", "id_ed25519",
		".npmrc", ".netrc", "auth.json", ".claude.json", ".credentials.json", ".ssh/config.md", ".aws/credentials", ".gnupg/x.md", ".kube/config",
		".docker/config.json", "a/.ssh/notes.md", "id_ecdsa", ".git-credentials", "auth.j\u017fon", ".\u017fsh/x.md"} {
		r.put(rel, "SECRET")
		for _, method := range []string{"file.read", "file.get", "file.write"} {
			for i, p := range []string{rel, r.wt + "/" + rel} {
				m := r.call(method, map[string]any{"agent": "alice", "path": p, "text": "x", "etag": "", "request_id": fmt.Sprint(method, rel, i)})
				if refusal(m) != "denied" || strings.Contains(fmt.Sprint(m), "U0VDUkVU") || strings.Contains(fmt.Sprint(m), "SECRET") {
					t.Errorf("%s %s: %v", method, p, m)
				}
			}
		}
		if b, _ := os.ReadFile(filepath.Join(r.wt, rel)); string(b) != "SECRET" {
			t.Errorf("%s was written: %q", rel, b)
		}
	}
	must(t, os.Symlink(filepath.Join(r.wt, ".ssh"), filepath.Join(r.wt, "keys")))
	if m := r.call("file.read", map[string]any{"agent": "alice", "path": r.wt + "/keys/config.md"}); refusal(m) != "denied" {
		t.Fatalf("a key folder by a link to it: %v", m)
	}
}

func TestGetReadsAPictureWholeAcrossChunksByARelativeOrAnAbsolutePath(t *testing.T) {
	r := newRig(t)
	png := picture(1200 << 10)
	r.put("shots/a.png", string(png))
	for _, params := range []map[string]any{{"agent": "alice", "path": "shots/a.png"}, {"path": r.wt + "/shots/a.png"}} {
		mime, b := r.whole(params)
		if mime != "image/png" || !bytes.Equal(b, png) {
			t.Fatalf("%v: %s, %d bytes", params, mime, len(b))
		}
	}
	r.put("clip.mov", "\x00\x00\x00\x14ftypqt  \x00\x00\x00\x00qt  ")
	if mime, _ := r.whole(map[string]any{"agent": "alice", "path": "clip.mov"}); mime != "video/quicktime" {
		t.Fatalf("a QuickTime video: %s", mime)
	}
	if g := refusal(r.get(map[string]any{"path": "shots/a.png"})); g != "bad:agent" {
		t.Fatalf("a relative path with no agent: %s", g)
	}
	if g := refusal(r.get(map[string]any{"path": r.wt + "/shots/a.png", "offset": len(png) + 1})); g != "bad:offset" {
		t.Fatalf("an offset past the end: %s", g)
	}
	n := 0
	for _, l := range r.logs {
		if strings.Contains(l, "file.get") && strings.Contains(l, "shots/a.png") && strings.Contains(l, fmt.Sprint(len(png))) {
			n++
		}
	}
	if n != 2 {
		t.Fatalf("each read is logged once with its path and size: %q", r.logs)
	}
}

func TestGetReadsAPathInTheAttachmentStoreByItsId(t *testing.T) {
	r := newRig(t)
	home := r.wt + "/home"
	must(t, os.MkdirAll(home+"/attachments/0123456789abcdef", 0o755))
	type call struct {
		id, rel string
		thumb   bool
	}
	var got []call
	r.env.Home, r.env.Attachments = home, &Attachments{Dir: home + "/attachments", Chunk: func(id, rel string, thumb bool, offset int64) (map[string]any, error) {
		got = append(got, call{id, rel, thumb})
		return map[string]any{"mime": "image/png", "bytes": 1, "offset": offset, "data": "AA==", "done": true}, nil
	}}
	result(t, r.get(map[string]any{"path": home + "/attachments/0123456789abcdef.png", "thumb": true}))
	result(t, r.get(map[string]any{"path": home + "/attachments/0123456789abcdef/a/b.txt"}))
	want := []call{{"0123456789abcdef", "", true}, {"0123456789abcdef", "a/b.txt", false}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("%v", got)
	}
}

func TestTheHandlineHomeOpensButNotItsLoginsSessionsOrBoard(t *testing.T) {
	r := newRig(t)
	home, err := filepath.EvalSymlinks(t.TempDir())
	must(t, err)
	r.env.Home = home
	for _, rel := range []string{"accounts/c1/.claude/notes.md", "backups/b.md", "agents/a1/browser/Login Data", "db.sqlite", "db.sqlite-wal", "shared/ok.md"} {
		must(t, os.MkdirAll(filepath.Dir(filepath.Join(home, rel)), 0o755))
		must(t, os.WriteFile(filepath.Join(home, rel), []byte("x"), 0o644))
		m := r.get(map[string]any{"path": home + "/" + rel})
		if want := map[bool]string{true: "", false: "denied"}[rel == "shared/ok.md"]; want == "" && m["error"] != nil || want != "" && refusal(m) != want {
			t.Errorf("%s: %v", rel, m)
		}
	}
}

func TestAFolderThatHoldsTheUserHomeOpensNothing(t *testing.T) {
	r := newRig(t)
	t.Setenv("HANDLINE_TEST_ROOT", r.wt)
	r.put("notes.md", "x")
	r.folders = []string{"/", filepath.Dir(r.wt), r.wt}
	if g := refusal(r.call("file.read", map[string]any{"path": r.wt + "/notes.md"})); g != "denied" {
		t.Fatalf("a path under folders that hold the home: %s", g)
	}
}

func TestARelativePathOpensInItsAgentsOwnWorktreeAlone(t *testing.T) {
	r := newRig(t)
	r.folders = nil
	r.put("notes.md", "# hi\n")
	if res := result(t, r.call("file.read", map[string]any{"agent": "alice", "path": "notes.md"})); res["text"] != "# hi\n" {
		t.Fatalf("%v", res)
	}
	if g := refusal(r.call("file.read", map[string]any{"path": r.wt + "/notes.md"})); g != "denied" {
		t.Fatalf("the worktree by its absolute path with no agent: %s", g)
	}
}

func TestAFileOtherThanTheOneCheckedIsNotRead(t *testing.T) {
	checked := fileon.Info{Dev: 1, Ino: 2, Links: 1}
	if single(checked, checked, "a.md") != nil {
		t.Fatal("the same file")
	}
	for _, opened := range []fileon.Info{{Dev: 1, Ino: 3, Links: 1}, {Dev: 9, Ino: 2, Links: 1}, {Dev: 1, Ino: 2, Links: 2}} {
		if single(checked, opened, "a.md") == nil {
			t.Fatalf("%+v was read", opened)
		}
	}
}
