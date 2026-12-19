package drops

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func put(t *testing.T, s *Store, handle, name string, body []byte, chunk int) string {
	t.Helper()
	upload, offset := "", 0
	for {
		end := min(offset+chunk, len(body))
		out, err := s.Put(handle, Chunk{Name: name, Bytes: int64(len(body)), Offset: int64(offset), Upload: upload, Data: body[offset:end]})
		if err != nil {
			t.Fatal(err)
		}
		upload, offset = out.Upload, end
		if out.Received != int64(end) {
			t.Fatalf("received %d, want %d", out.Received, end)
		}
		if end == len(body) {
			if out.Path == "" {
				t.Fatal("the last chunk names no path")
			}
			return out.Path
		} else if out.Path != "" {
			t.Fatalf("a path before the file is whole: %s", out.Path)
		}
	}
}

// unknown fails unless the chunk is refused as of no upload.
func unknown(t *testing.T, s *Store, handle string, in Chunk, what string) {
	t.Helper()
	if _, err := s.Put(handle, in); As(err) == nil || !As(err).Unknown {
		t.Fatalf("%s: %v", what, err)
	}
}

// A file comes in chunks and is kept whole under its own name, in the store's folder; two of one name dropped on one window are both kept.
func TestADropIsKeptWholeUnderItsOwnName(t *testing.T) {
	s := New(t.TempDir())
	body := []byte(strings.Repeat("key material ", 1000))
	p := put(t, s, "%3", "../AuthKey.p8", body, 4096)
	if filepath.Base(p) != "AuthKey.p8" || !strings.HasPrefix(p, s.Dir+string(filepath.Separator)) {
		t.Fatalf("kept at %s", p)
	}
	if got, _ := os.ReadFile(p); string(got) != string(body) {
		t.Fatal("the file is not what was sent")
	}
	q := put(t, s, "%3", "AuthKey.p8", []byte("another"), 10)
	if q == p {
		t.Fatal("a second drop of one name overwrote the first")
	}
	if files := s.Files("%3"); len(files) != 2 {
		t.Fatalf("files: %v", files)
	}
}

// A file over the cap is refused on its first chunk, naming its size; a chunk not at where the upload stands says where that is.
func TestTheCapAndTheOffset(t *testing.T) {
	s := New(t.TempDir())
	_, err := s.Put("%3", Chunk{Name: "big.mov", Bytes: MaxBytes + 1, Data: []byte("x")})
	if e := As(err); e == nil || !e.Limit || !strings.Contains(e.Message, "big.mov is 100.0 MB") || !strings.Contains(e.Message, "at most 100.0 MB") {
		t.Fatalf("over the cap: %v", err)
	}
	if _, err := s.Put("%3", Chunk{Name: "ok", Bytes: MaxBytes, Data: []byte("x")}); err != nil {
		t.Fatalf("at the cap: %v", err)
	}
	out, _ := s.Put("%3", Chunk{Name: "a", Bytes: 4, Data: []byte("ab")})
	_, err = s.Put("%3", Chunk{Name: "a", Bytes: 4, Offset: 1, Upload: out.Upload, Data: []byte("cd")})
	if e := As(err); e == nil || e.Field != "offset" || e.Received != 2 {
		t.Fatalf("a chunk at the wrong offset: %v", err)
	}
	unknown(t, s, "%4", Chunk{Name: "a", Bytes: 4, Offset: 2, Upload: out.Upload, Data: []byte("cd")}, "an upload of another window")
}

// A window's drops go when it closes, and a sweep removes those of each window no longer open, and uploads no chunk reached for too long.
func TestRemoveAndSweep(t *testing.T) {
	now := time.Now()
	s := New(t.TempDir())
	s.Now = func() time.Time { return now }
	a := put(t, s, "%3", "a", []byte("a"), 1)
	b := put(t, s, "node:%4", "b", []byte("b"), 1)
	c := put(t, s, "%5", "c", []byte("c"), 1)
	if err := s.Remove("%3"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(a); !os.IsNotExist(err) {
		t.Fatal("a closed window's drop stays")
	}
	s.Sweep(func() map[string]bool { return nil })
	if _, err := os.Stat(b); err != nil {
		t.Fatal("a sweep that cannot tell which windows are open removed a drop")
	}
	open, _ := s.Put("%5", Chunk{Name: "half", Bytes: 2, Data: []byte("h")})
	s.Sweep(func() map[string]bool { return map[string]bool{"%5": true} })
	if _, err := os.Stat(b); !os.IsNotExist(err) {
		t.Fatal("the drop of a window no longer open stays")
	}
	if _, err := os.Stat(c); err != nil {
		t.Fatal("an open window's drop was removed")
	}
	now = now.Add(UploadTTL + time.Second)
	s.Sweep(func() map[string]bool { return map[string]bool{"%5": true} })
	unknown(t, s, "%5", Chunk{Name: "half", Bytes: 2, Offset: 1, Upload: open.Upload, Data: []byte("f")}, "an upload left past its time")
	if _, err := os.Stat(c); err != nil {
		t.Fatal("a whole drop of an open window went with an old upload")
	}
	if got := s.Handles(); len(got) != 1 || got[0] != "%5" {
		t.Fatalf("handles: %v", got)
	}
}

// What a command prints of a dropped file is masked; a file too large to be a key is left.
func TestMask(t *testing.T) {
	s := New(t.TempDir())
	put(t, s, "%3", "AuthKey.p8", []byte("key file\nfake key text for the mask test, line one\nend of key\n"), 64)
	big := []byte(strings.Repeat("y", MaxMasked) + "z")
	put(t, s, "%3", "big.txt", big, MaxChunk)
	got := s.Mask("%3", []string{"$ cat AuthKey.p8", "fake key text for the mask test, line one", "done"})
	if strings.Contains(strings.Join(got, "\n"), "fake key text") || got[2] != "done" {
		t.Fatalf("masked: %q", got)
	}
	if rows := s.Mask("%9", []string{"plain"}); len(rows) != 1 || rows[0] != "plain" {
		t.Fatalf("a window with no drop: %q", rows)
	}
}
