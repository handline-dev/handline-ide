package attachments

import (
	"cmp"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"slices"
	"strings"
	"syscall"

	"github.com/handline/handline/go/protocol/rpc"
)

// FolderFile is one file of a folder (attachment.files).
type FolderFile struct {
	Path, Name, Mime string
	Size             int64
}

// Map is the FolderFile as the contract has it.
func (f FolderFile) Map() map[string]any {
	return map[string]any{"path": f.Path, "name": f.Name, "mime": f.Mime, "size": f.Size}
}

// openFolder opens folder id as a root nothing read through can leave; field names the param a non-folder id is refused on.
func (s *Store) openFolder(id, field string) (*os.Root, error) {
	info, err := s.Lookup(id)
	if err != nil {
		return nil, err
	}
	if !info.IsFolder() {
		return nil, rpc.BadParam(field+" is only for a folder: a file is read with attachment.get alone", field)
	}
	r := openDirectory(s.Path(info))
	if r == nil {
		return nil, unknownImage(id)
	}
	return r, nil
}

// openDirectory pins the directory at path after verifying that its final component is a directory entry.
func openDirectory(path string) *os.Root {
	st, err := os.Lstat(path)
	if err != nil || !st.IsDir() {
		return nil
	}
	r, err := os.OpenRoot(path)
	if err != nil {
		return nil
	}
	if opened, err := r.Stat("."); err != nil || !os.SameFile(st, opened) { // swapped for a link after the Lstat
		r.Close()
		return nil
	}
	return r
}

// openRegular opens p in r without blocking on a FIFO, and only when the opened file is a regular one.
func openRegular(r *os.Root, p string) (*os.File, bool) {
	f, err := r.OpenFile(p, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	if st, err := f.Stat(); err != nil || !st.Mode().IsRegular() {
		f.Close()
		return nil, false
	}
	return f, true
}

// Files lists the regular files of folder id by their path inside it; a link or anything else that is not a file is left out.
func (s *Store) Files(id string) ([]FolderFile, error) {
	r, err := s.openFolder(id, "id")
	if err != nil {
		return nil, err
	}
	defer r.Close()
	out := []FolderFile{} // [] in the reply, never null
	err = fs.WalkDir(r.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil && p == "." {
			return err
		}
		if err != nil || !d.Type().IsRegular() { // an entry gone or unreadable mid-walk is left out
			return nil
		}
		f, ok := openRegular(r, p)
		if !ok {
			return nil
		}
		defer f.Close()
		st, err := f.Stat()
		if err != nil {
			return nil
		}
		out = append(out, FolderFile{Path: p, Name: d.Name(), Mime: fileMime(f, d.Name()), Size: st.Size()})
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, unknownImage(id)
	}
	if err != nil {
		return nil, fmt.Errorf("list folder %s: %w", id, err)
	}
	slices.SortFunc(out, func(a, b FolderFile) int { return cmp.Compare(a.Path, b.Path) })
	return out, nil
}

// GetFile reads the file at rel inside folder id from offset: one chunk. A rel that is not a plain path inside the folder, or that
// passes through a link, is bad_request, field path.
func (s *Store) GetFile(id, rel string, offset int64) (*GetOut, error) {
	r, err := s.openFolder(id, "path")
	if err != nil {
		return nil, err
	}
	defer r.Close()
	if !ValidRel(rel) {
		return nil, rpc.BadParam("path is a path inside the folder: no empty, . or .. part, no leading /", "path")
	}
	var st fs.FileInfo
	parts := strings.Split(rel, "/")
	for i := range parts {
		if st, err = r.Lstat(strings.Join(parts[:i+1], "/")); err != nil {
			return nil, noFile(id, rel)
		}
		if st.Mode()&fs.ModeSymlink != 0 {
			return nil, rpc.BadParam("path passes through a link: only the folder's own files are read", "path")
		}
	}
	if !st.Mode().IsRegular() {
		return nil, rpc.BadParam("path names a file in the folder, not a directory", "path")
	}
	f, ok := openRegular(r, rel)
	if !ok {
		return nil, noFile(id, rel)
	}
	defer f.Close()
	return chunkOf(f, fileMime(f, path.Base(rel)), offset)
}

func noFile(id, rel string) error {
	e := unknownImage(id)
	e.Message = "the folder holds no file at " + rel
	return e
}

// byEnding are the types told by a file's ending; any other is told by its first bytes, so a reply is the same on every machine.
var byEnding = map[string]string{
	".md": "text/markdown", ".markdown": "text/markdown", ".png": "image/png", ".jpg": "image/jpeg", ".jpeg": "image/jpeg",
	".gif": "image/gif", ".webp": "image/webp", ".svg": "image/svg+xml", ".pdf": "application/pdf", ".json": "application/json",
	".html": "text/html", ".htm": "text/html", ".css": "text/css", ".mp4": "video/mp4", ".mov": "video/quicktime",
	".m4a": "audio/mp4", ".mp3": "audio/mpeg", ".wav": "audio/wav",
}

// fileMime is a folder file's type: by its ending, else by its first bytes. Its upload's type is not kept.
func fileMime(f io.ReaderAt, name string) string {
	if t, ok := byEnding[strings.ToLower(path.Ext(name))]; ok {
		return t
	}
	head := make([]byte, 512)
	n, _ := f.ReadAt(head, 0)
	t := http.DetectContentType(head[:n])
	if i := strings.IndexByte(t, ';'); i >= 0 {
		t = t[:i]
	}
	if mimePattern.MatchString(t) {
		return t
	}
	return "application/octet-stream"
}
