package filerw

import (
	"encoding/base64"
	"net/http"
	"path"
	"path/filepath"
	"strings"

	"github.com/handline/handline/go/internal/fileon"
	"github.com/handline/handline/go/protocol/rpc"
)

// Attachments is the daemon's attachment store as file.get reads it: Dir is the folder it keeps its files in, and Chunk is one chunk of
// attachment id, of its file rel when it is a folder, as attachment.get answers.
type Attachments struct {
	Dir   string
	Chunk func(id, rel string, thumb bool, offset int64) (map[string]any, error)
}

// videoTypes are the videos a picture's sniff does not know by their first bytes, by their ending.
var videoTypes = map[string]string{".mp4": "video/mp4", ".m4v": "video/mp4", ".mov": "video/quicktime", ".webm": "video/webm"}

// mimeOf is the type the first bytes of a file say, the ending's for a video they do not name.
func mimeOf(name string, head []byte) string {
	m := http.DetectContentType(head)
	if v, ok := videoTypes[strings.ToLower(path.Ext(name))]; ok && (m == "application/octet-stream" || strings.HasPrefix(m, "video/")) {
		return v
	}
	return m
}

// get is file.get: one chunk of a file's bytes by its path, an attachment's through the store by its id.
func (e *Env) get(c *rpc.Conn, p map[string]any) (any, error) {
	given, _ := p["path"].(string)
	thumb := false
	if v := p["thumb"]; v != nil {
		var ok bool
		if thumb, ok = v.(bool); !ok {
			return nil, rpc.BadParam("thumb is true or false", "thumb")
		}
	}
	var offset int64
	if v := p["offset"]; v != nil {
		var ok bool
		if offset, ok = rpc.AsInt(v); !ok || offset < 0 {
			return nil, rpc.BadParam("offset is where the chunk starts in the file", "offset")
		}
	}
	if err := checkPath(given); err != nil {
		return nil, err
	}
	if id, rel, ok := e.attachmentAt(given); ok {
		if offset == 0 {
			e.logf("  file.get by %s: %s, attachment %s", c.Caller.Actor(), given, id)
		}
		return e.Attachments.Chunk(id, rel, thumb && rel == "", offset)
	}
	_, rel, root, err := e.target(p)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	fi, err := root.Lstat(rel)
	switch {
	case err != nil:
		return nil, failed(err, rpc.NotFoundError(given+" is not there"))
	case !fi.Mode.IsRegular():
		return nil, rpc.BadParam(given+" is not a file", "path")
	case offset > fi.Size:
		return nil, rpc.BadParam("offset is within the file", "offset")
	}
	b, opened, err := root.ReadAt(rel, offset, fileon.Chunk)
	if err != nil {
		return nil, failed(err, rpc.BadParam("cannot read "+given, "path"))
	}
	if err := single(fi, opened, given); err != nil {
		return nil, err
	}
	head := b
	if offset > 0 {
		if head, _, err = root.ReadAt(rel, 0, 512); err != nil {
			return nil, failed(err, rpc.BadParam("cannot read "+given, "path"))
		}
	}
	if offset == 0 {
		e.logf("  file.get by %s: %s (%d bytes)", c.Caller.Actor(), given, opened.Size)
	}
	return map[string]any{"mime": mimeOf(rel, head), "bytes": opened.Size, "offset": offset, "data": base64.StdEncoding.EncodeToString(b), "done": offset+int64(len(b)) >= opened.Size}, nil
}

// attachmentAt is the attachment an absolute or ~/ path names in the store, and the file inside it for a folder's: ok is false for a
// path outside the store.
func (e *Env) attachmentAt(given string) (id, rel string, ok bool) {
	abs := e.absolute(given)
	if e.Attachments == nil || abs == "" {
		return "", "", false
	}
	store, err := filepath.EvalSymlinks(e.Attachments.Dir)
	if err != nil {
		return "", "", false
	}
	dir, err := realOf(path.Dir(abs))
	if err != nil || !inside(dir+"/", filepath.ToSlash(store)) {
		return "", "", false
	}
	in := strings.TrimPrefix(path.Join(dir, path.Base(abs)), filepath.ToSlash(store)+"/")
	first, rest, folder := strings.Cut(in, "/")
	if folder {
		return first, rest, true
	}
	id, _, _ = strings.Cut(first, ".")
	return id, "", true
}
