package sim

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The idb tools are fetched the first time a simulator is watched without them: only a person who watches an iOS Simulator needs them,
// and the release is 31 MB. The release (facebook/idb, MIT) is pinned by version and checksum, and a download that differs is refused.
const (
	idbVersion = "v1.8.0"
	idbSHA256  = "0c6712efea15926e163160bce2295c02a01dd26b2e488089536e2f18028c4c3a"
	idbAsset   = "https://github.com/facebook/idb/releases/download/" + idbVersion + "/idb-companion.macos-arm64.tar.gz"
	// idbStale is how long a part folder left by a fetch that died holds the next one off.
	idbStale = 30 * time.Minute
)

// idbMaxBytes is the most a release may unpack to, so a wrong archive cannot fill the disk.
const idbMaxBytes = 1 << 30

var idbFetching sync.Mutex // one fetch at a time in this process; the part folder holds other processes off

// idbSource is where the tools come from: the pinned release, or a test's own.
type idbSource struct{ url, sha256 string }

var pinnedIdb = idbSource{idbAsset, idbSHA256}

// fetchIdbOnWatch is whether a watch without the tools starts the fetch; this package's tests turn it off so none downloads.
var fetchIdbOnWatch = true

// fetchIdbInBackground starts the one fetch of the idb tools into <sim home>/idb unless they are there or a fetch is running. The release
// is arm64 only, so any other machine keeps the driver's path. A failure is logged once and the next watch tries again.
func (e *Env) fetchIdbInBackground() {
	if !fetchIdbOnWatch || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" || os.Getenv("HANDLINE_SIM_IDB") != "" {
		return
	}
	go func() {
		if err := e.fetchIdb(pinnedIdb); err != nil {
			log.Printf("sim: the idb tools were not fetched: %v", err)
		}
	}()
}

// fetchIdb downloads src, checks it, unpacks it into <sim home>/idb.part and renames that to <sim home>/idb. It does nothing when the
// tools are there or another fetch holds the part folder.
func (e *Env) fetchIdb(src idbSource) error {
	if !idbFetching.TryLock() {
		return nil
	}
	defer idbFetching.Unlock()
	final, part := e.dir("idb"), e.dir("idb.part")
	if _, err := os.Stat(filepath.Join(final, companionTool)); err == nil {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(part), 0o755); err != nil {
		return err
	}
	if fi, err := os.Stat(part); err == nil {
		if time.Since(fi.ModTime()) < idbStale {
			return nil // another process is fetching
		}
		_ = os.RemoveAll(part)
	}
	if err := os.Mkdir(part, 0o755); err != nil {
		return nil // lost the race to another process
	}
	if err := unpackIdb(src, part); err != nil {
		_ = os.RemoveAll(part)
		return err
	}
	_ = os.RemoveAll(final) // a half-made folder with no companion
	if err := os.Rename(part, final); err != nil {
		_ = os.RemoveAll(part)
		return err
	}
	return nil
}

// unpackIdb downloads src into the file it checks and then unpacks into dir, so nothing of an archive that differs is ever unpacked.
func unpackIdb(src idbSource, dir string) error {
	archive, err := os.CreateTemp(filepath.Dir(dir), "idb-*.tar.gz")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	defer archive.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.url, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", src.url, resp.Status)
	}
	sum := sha256.New()
	if _, err := io.Copy(io.MultiWriter(archive, sum), io.LimitReader(resp.Body, idbMaxBytes)); err != nil {
		return err
	}
	if got := hex.EncodeToString(sum.Sum(nil)); got != src.sha256 {
		return fmt.Errorf("the download's checksum is %s, not the pinned %s", got, src.sha256)
	}
	if _, err := archive.Seek(0, io.SeekStart); err != nil {
		return err
	}
	if err := untarInto(archive, dir); err != nil {
		return err
	}
	// The release carries no licence file of its own.
	return os.WriteFile(filepath.Join(dir, "NOTICE"), []byte("idb "+idbVersion+" (https://github.com/facebook/idb), MIT licence, fetched by Handline.\n"), 0o644)
}

// untarInto unpacks a gzipped tar into dir: files, folders and symlinks that stay inside it.
func untarInto(r io.Reader, dir string) error {
	gz, err := gzip.NewReader(r)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	root := filepath.Clean(dir) + string(os.PathSeparator)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		target := filepath.Join(dir, h.Name)
		if target != filepath.Clean(dir) && !strings.HasPrefix(target, root) {
			return fmt.Errorf("the archive names %q outside its folder", h.Name)
		}
		switch h.Typeflag {
		case tar.TypeDir:
			err = os.MkdirAll(target, 0o755)
		case tar.TypeReg:
			err = writeIdbFile(tr, target, h.FileInfo().Mode().Perm())
		case tar.TypeSymlink:
			if resolved := filepath.Join(filepath.Dir(target), h.Linkname); !strings.HasPrefix(resolved, root) {
				return fmt.Errorf("the archive links %q outside its folder", h.Name)
			}
			if err = os.MkdirAll(filepath.Dir(target), 0o755); err == nil {
				err = os.Symlink(h.Linkname, target)
			}
		}
		if err != nil {
			return err
		}
	}
}

func writeIdbFile(r io.Reader, target string, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(r, idbMaxBytes)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
