package attachments

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/protocol/rpc"
)

// A folder's files are kept as they are: an empty one goes in as one empty chunk, one over the image cap opens, and one whose type
// says image but whose bytes do not is kept. Outside a folder the image rules stand.
func TestAFoldersFilesAreNotHeldToImageRules(t *testing.T) {
	s, _, q := testStore(t)
	f, err := s.Folder("game")
	if err != nil {
		t.Fatal(err)
	}
	out, err := s.Put(q, PutIn{Name: ".gitkeep", Mime: "application/octet-stream", Bytes: 0, Folder: f.ID, Rel: "assets/.gitkeep"})
	if err != nil || out.Attachment == nil || out.Attachment.Files != 1 {
		t.Fatalf("an empty file: %+v %v", out, err)
	}
	if st, err := os.Stat(filepath.Join(s.Path(*f), "assets", ".gitkeep")); err != nil || st.Size() != 0 {
		t.Fatalf("on disk: %v %v", st, err)
	}
	if _, err := s.Put(q, PutIn{Name: "x.png", Mime: "image/png", Bytes: 4, Data: []byte("abcd"), Folder: f.ID, Rel: "x.png"}); err != nil {
		t.Errorf("a .png that is not one: %v", err)
	}
	big, err := s.Put(q, PutIn{Name: "big.bin", Mime: "application/octet-stream", Bytes: 11 << 20, Data: make([]byte, 1024), Folder: f.ID, Rel: "big.bin"})
	if err != nil || big.Received != 1024 {
		t.Errorf("an 11 MiB file opens: %+v %v", big, err)
	}

	png, err := s.Put(q, PutIn{Name: "y.png", Mime: "image/png", Bytes: 6, Data: []byte("ab"), Folder: f.ID, Rel: "y.png"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Put(q, PutIn{Name: "y.png", Mime: "image/png", Bytes: 6, Offset: 2, Upload: png.Upload, Data: []byte("cdef")}); err != nil {
		t.Errorf("a later chunk of a folder's .png is not checked as an image: %v", err)
	}
	_, err = s.Put(q, PutIn{Name: "e", Mime: "text/plain", Bytes: 0, Data: []byte("x"), Folder: f.ID, Rel: "e"})
	wantErr(t, err, "bad_request", "data", "")
	if left := s.glob("uploads", "*.json"); len(left) != 1 { // the 11 MiB one still uploading
		t.Errorf("an empty file sent with data leaves its upload: %q", left)
	}

	_, err = s.Put(q, PutIn{Name: "e.txt", Mime: "text/plain", Bytes: 0})
	wantErr(t, err, "bad_request", "bytes", "")
	_, err = s.Put(q, PutIn{Name: "big.bin", Mime: "application/octet-stream", Bytes: 11 << 20, Data: make([]byte, 1024)})
	wantErr(t, err, "refused", "", "limit")
	_, err = s.Put(q, PutIn{Name: "x.png", Mime: "image/png", Bytes: 4, Data: []byte("abcd")})
	wantErr(t, err, "bad_request", "data", "")
}

// A refused file of a folder is named by its path in the folder, first chunk or later, and logged once; the unsent cap says the file's
// size and the cap.
func TestARefusedFolderFileIsNamedAndLogged(t *testing.T) {
	s, _, q := testStore(t)
	var logs []string
	s.Log = func(format string, a ...any) { logs = append(logs, fmt.Sprintf(format, a...)) }
	f, err := s.Folder("game")
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Put(q, PutIn{Name: "intro.mov", Mime: "video/quicktime", Bytes: MaxUnsent + 1, Data: []byte("x"), Folder: f.ID, Rel: "assets/intro.mov"})
	wantErr(t, err, "refused", "", "limit")
	e := err.(*rpc.Error)
	if want := "assets/intro.mov is 100.0 MB, and 0 B waits to send already: the files waiting to send hold at most 100.0 MB"; e.Message != want || e.Data["reason"] != want {
		t.Errorf("%q, want %q (reason %v)", e.Message, want, e.Data["reason"])
	}
	out, err := s.Put(q, PutIn{Name: "a.txt", Mime: "text/plain", Bytes: 2, Data: []byte("a"), Folder: f.ID, Rel: "docs/a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Put(q, PutIn{Name: "a.txt", Mime: "text/plain", Bytes: 2, Offset: 1, Upload: out.Upload, Data: []byte("bc")})
	wantErr(t, err, "bad_request", "data", "")
	if msg := err.(*rpc.Error).Message; msg != "docs/a.txt: the chunk runs past the end of the file" {
		t.Errorf("a later chunk: %q", msg)
	}
	if len(logs) != 2 || !strings.Contains(logs[0], `"assets/intro.mov"`) || !strings.Contains(logs[1], `"docs/a.txt"`) {
		t.Errorf("logs %q", logs)
	}
	b, err := s.Put(q, PutIn{Name: "b.txt", Mime: "text/plain", Bytes: 2, Data: []byte("b"), Folder: f.ID, Rel: "docs/b.txt"})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Put(q, PutIn{Name: "b.txt", Mime: "text/plain", Bytes: 2, Offset: 0, Upload: b.Upload, Data: []byte("b")})
	wantErr(t, err, "bad_request", "offset", "")
	if len(logs) != 2 {
		t.Errorf("an offset refused (a resume) is not logged: %v %q", err, logs)
	}
	_, err = s.Put(q, PutIn{Name: "z", Mime: "text/plain", Bytes: 1, Data: []byte("z"), Folder: f.ID, Rel: "bad\nline"})
	wantErr(t, err, "bad_request", "rel_path", "")
	if msg := err.(*rpc.Error).Message; strings.Contains(msg, "bad") || len(logs) != 2 {
		t.Errorf("a rel that is no path is not echoed or logged: %q %q", msg, logs)
	}
	_, err = s.Put(q, PutIn{Name: "big.bin", Mime: "application/octet-stream", Bytes: MaxUnsent + 1, Data: []byte("x")})
	wantErr(t, err, "refused", "", "limit")
	if msg := err.(*rpc.Error).Message; strings.Contains(msg, "big.bin") || len(logs) != 2 {
		t.Errorf("a file outside a folder is not named or logged: %q %q", msg, logs)
	}
}
