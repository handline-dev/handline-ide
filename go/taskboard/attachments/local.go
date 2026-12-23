package attachments

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/protocol/rpc"
)

// Local is a file read from this machine, not kept yet: ID is the attachment it is once Keep keeps it.
type Local struct {
	ID, Name, mime string
	data           []byte
}

// ReadLocal reads the file at path, of any type, or, for picture, only an image; field is the param a refusal names.
func ReadLocal(q db.Q, home, by string, founder bool, path string, picture bool, field string) (Local, error) {
	roots, err := Roots(q, home, by, founder)
	if err != nil {
		return Local{}, err
	}
	b, err := ReadUnder(path, roots, MaxImage, "file", field)
	if err != nil {
		return Local{}, err
	}
	name, mime := FileName(filepath.Base(path)), Sniff(b)
	if mime == "" {
		if picture {
			return Local{}, rpc.BadParam(name+" is not a PNG, JPEG, GIF or WebP picture by its first bytes", field)
		}
		if mime = fileMime(bytes.NewReader(b), name); kinds[mime] != "" {
			mime = "application/octet-stream" // an image's ending on bytes that are none
		}
	}
	return Local{ID: newID(), Name: name, mime: mime, data: b}, nil
}

// Keep keeps files, each never claimed swept like an unsent upload; drop takes them away again, for a change that was refused after all.
func (s *Store) Keep(files []Local) (drop func(), err error) {
	var kept []Info
	drop = func() {
		for _, i := range kept {
			s.remove(i)
		}
	}
	for _, f := range files {
		info, err := s.add(f.ID, f.Name, f.mime, f.data)
		if err != nil {
			drop()
			return nil, err
		}
		kept = append(kept, info)
	}
	return drop, nil
}

// Sum is a digest of what attachment id holds, and its name.
func (s *Store) Sum(id string) (sum, name string, err error) {
	info, err := s.Lookup(id)
	if err != nil {
		return "", "", err
	}
	if info.IsFolder() {
		return "", info.Name, nil
	}
	b, err := os.ReadFile(s.Path(info))
	if err != nil {
		return "", "", err
	}
	return fmt.Sprintf("%x", sha256.Sum256(b)), info.Name, nil
}
