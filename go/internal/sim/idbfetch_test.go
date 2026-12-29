package sim

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func init() { fetchIdbOnWatch = false }

// idbArchive is a small release: the two tools and a framework file beside them.
func idbArchive(t *testing.T, extra func(*tar.Writer)) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	for name, body := range map[string]string{"idb_companion": "#!/bin/sh\n", "sim-video": "#!/bin/sh\n", "Frameworks/F.framework/F": "binary"} {
		if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		_, _ = tw.Write([]byte(body))
	}
	if extra != nil {
		extra(tw)
	}
	_ = tw.Close()
	_ = gz.Close()
	sum := sha256.Sum256(buf.Bytes())
	return buf.Bytes(), hex.EncodeToString(sum[:])
}

func serve(body []byte) *httptest.Server {
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write(body) }))
}

// A release that matches its pinned checksum is unpacked whole into the part folder, which then becomes the tools' folder.
func TestTheIdbToolsAreUnpackedIntoThePartFolderThenRenamed(t *testing.T) {
	archive, sum := idbArchive(t, nil)
	srv := serve(archive)
	defer srv.Close()
	e := &Env{Home: t.TempDir()}
	if err := e.fetchIdb(idbSource{srv.URL, sum}); err != nil {
		t.Fatal(err)
	}
	for _, f := range []string{"idb_companion", "sim-video", "Frameworks/F.framework/F", "NOTICE"} {
		if _, err := os.Stat(filepath.Join(e.dir("idb"), f)); err != nil {
			t.Errorf("%s: %v", f, err)
		}
	}
	if _, err := os.Stat(e.dir("idb.part")); !os.IsNotExist(err) {
		t.Errorf("the part folder is left: %v", err)
	}
	if fi, _ := os.Stat(filepath.Join(e.dir("idb"), "idb_companion")); fi == nil || fi.Mode().Perm()&0o100 == 0 {
		t.Errorf("the companion is not executable: %v", fi)
	}
	if err := e.fetchIdb(idbSource{"http://127.0.0.1:1/never", sum}); err != nil { // already there: nothing is fetched
		t.Fatal(err)
	}
}

// A download whose checksum differs from the pinned one is refused: nothing is unpacked and no part folder is left.
func TestAnIdbDownloadThatDiffersFromItsChecksumIsRefused(t *testing.T) {
	archive, _ := idbArchive(t, nil)
	srv := serve(archive)
	defer srv.Close()
	e := &Env{Home: t.TempDir()}
	if err := e.fetchIdb(idbSource{srv.URL, "00"}); err == nil {
		t.Fatal("a download that differs was accepted")
	}
	for _, d := range []string{"idb", "idb.part"} {
		if _, err := os.Stat(e.dir(d)); !os.IsNotExist(err) {
			t.Errorf("%s exists after a refusal: %v", d, err)
		}
	}
}

// An archive that names a file outside its folder is refused even when its checksum is the pinned one.
func TestAnIdbArchiveThatEscapesItsFolderIsRefused(t *testing.T) {
	archive, sum := idbArchive(t, func(tw *tar.Writer) {
		_ = tw.WriteHeader(&tar.Header{Name: "../escape", Mode: 0o644, Size: 1, Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte("x"))
	})
	srv := serve(archive)
	defer srv.Close()
	e := &Env{Home: t.TempDir()}
	if err := e.fetchIdb(idbSource{srv.URL, sum}); err == nil {
		t.Fatal("an archive that escapes was unpacked")
	}
	if _, err := os.Stat(e.dir("idb")); !os.IsNotExist(err) {
		t.Fatalf("idb exists: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(e.dir("idb.part")), "escape")); !os.IsNotExist(err) {
		t.Fatalf("a file was written outside: %v", err)
	}
}
