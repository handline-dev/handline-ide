package attachments

import (
	"database/sql"
	"encoding/base64"
	"fmt"

	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/protocol/rpc"
)

// Register adds the attachment methods. attachment.remove keeps no reply and leaves its own write event so a dry run leaves no record.
func Register(srv *rpc.Server, s *Store, emit Emit) {
	srv.Register("attachment.put", rpc.Method{Handler: s.put})
	srv.Register("attachment.folder", rpc.Method{Handler: s.folder})
	srv.Register("attachment.discard", rpc.Method{Handler: s.discard})
	srv.Register("attachment.get", rpc.Method{Verbatim: true, Handler: s.get})
	srv.Register("attachment.files", rpc.Method{Handler: s.files})
	srv.Register("attachment.remove", rpc.Method{Unkept: true, OwnEvent: true, Handler: s.removeMethod(emit)})
}

func (s *Store) put(c *rpc.Conn, p map[string]any) (any, error) {
	in := PutIn{}
	name, ok := p["name"].(string)
	if !ok || FileName(name) == "" {
		return nil, rpc.BadParam("name is the file's name", "name")
	}
	in.Name = name
	if in.Mime, ok = p["mime"].(string); !ok {
		return nil, rpc.BadParam("mime is a type such as application/pdf", "mime")
	}
	if in.Bytes, ok = rpc.AsInt(p["bytes"]); !ok {
		return nil, rpc.BadParam("bytes is the size of the whole file", "bytes")
	}
	if v := p["offset"]; v != nil {
		if in.Offset, ok = rpc.AsInt(v); !ok || in.Offset < 0 {
			return nil, rpc.BadParam("offset is where the chunk starts in the file", "offset")
		}
	}
	if v := p["upload"]; v != nil {
		if in.Upload, ok = v.(string); !ok {
			return nil, rpc.BadParam("upload is an upload id", "upload")
		}
	}
	for _, f := range []struct {
		key string
		to  *string
	}{{"folder", &in.Folder}, {"rel_path", &in.Rel}} {
		if v := p[f.key]; v != nil {
			if *f.to, ok = v.(string); !ok || *f.to == "" {
				return nil, rpc.BadParam(f.key+" is text", f.key)
			}
		}
	}
	draft, err := parseDraft(c, p)
	if err != nil {
		return nil, err
	}
	if draft.Draft != "" && (in.Offset != 0 || in.Upload != "" || in.Folder != "" || p["destination"] == "drop") {
		return nil, rpc.BadParam("draft goes on the first chunk of a standalone attachment", "draft")
	}
	in.ownedDraft = draft
	switch {
	case in.Upload != "" && in.Folder != "":
		return nil, rpc.BadParam("folder and rel_path go only on the chunk at offset 0", "folder")
	case in.Upload != "" && in.Rel != "":
		return nil, rpc.BadParam("folder and rel_path go only on the chunk at offset 0", "rel_path")
	case in.Rel != "" && in.Folder == "":
		return nil, rpc.BadParam("folder is an id from attachment.folder", "folder")
	}
	data, ok := p["data"].(string)
	if !ok {
		return nil, rpc.BadParam("data is the chunk, in base64", "data")
	}
	if in.Data, err = base64.StdEncoding.DecodeString(data); err != nil {
		return nil, rpc.BadParam("data is not base64", "data")
	}
	if dest, given := p["destination"]; given && dest != nil {
		return s.dropped(c, p, in)
	}
	var out *PutOut
	res, err := c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		var err error
		if out, err = s.Put(tx, in); err != nil {
			return nil, err
		}
		r := map[string]any{"accepted": true, "said": fmt.Sprintf("%d of %d bytes", out.Received, in.Bytes), "upload": out.Upload, "received": out.Received}
		if out.Attachment != nil {
			r["attachment"] = out.Attachment.Map()
		}
		return r, nil
	})
	return res, err
}

// dropped is attachment.put with destination drop: the chunk goes to the window named, on whichever machine it runs (Drop).
func (s *Store) dropped(c *rpc.Conn, p map[string]any, in PutIn) (any, error) {
	if dest, _ := p["destination"].(string); dest != "drop" {
		return nil, rpc.BadParam("destination is drop, or absent for a chat attachment", "destination")
	}
	terminal, _ := p["terminal"].(string)
	switch {
	case terminal == "":
		return nil, rpc.BadParam("terminal is the handle of the window the file was dropped on", "terminal")
	case in.Folder != "":
		return nil, rpc.BadParam("a drop is one file: no folder", "folder")
	case in.Rel != "":
		return nil, rpc.BadParam("a drop is one file: no rel_path", "rel_path")
	case s.Drop == nil:
		return nil, rpc.Refused("this daemon takes no dropped file", "unsupported", "")
	}
	return s.Drop(c, terminal, drops.Chunk{Name: in.Name, Bytes: in.Bytes, Offset: in.Offset, Upload: in.Upload, Data: in.Data})
}

func (s *Store) folder(c *rpc.Conn, p map[string]any) (any, error) {
	name, _ := p["name"].(string)
	draft, err := parseDraft(c, p)
	if err != nil {
		return nil, err
	}
	return c.Effect(func(tx *sql.Tx) (map[string]any, error) {
		if err := s.Sweep(tx); err != nil {
			return nil, err
		}
		info, err := s.createFolder(tx, name, draft)
		if err != nil {
			return nil, err
		}
		return map[string]any{"accepted": true, "said": "folder " + info.Name + " opened", "attachment": info.Map()}, nil
	})
}

func (s *Store) get(_ *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["id"].(string)
	if !ok || !ValidID(id) {
		return nil, rpc.BadParam("id is an attachment id", "id")
	}
	thumb := false
	if v := p["thumb"]; v != nil {
		if thumb, ok = v.(bool); !ok {
			return nil, rpc.BadParam("thumb is true or false", "thumb")
		}
	}
	var offset int64
	if v := p["offset"]; v != nil {
		if offset, ok = rpc.AsInt(v); !ok || offset < 0 {
			return nil, rpc.BadParam("offset is where the chunk starts in the file", "offset")
		}
	}
	rel := ""
	if v := p["path"]; v != nil {
		switch rel, ok = v.(string); {
		case !ok || rel == "":
			return nil, rpc.BadParam("path is a file's path inside the folder", "path")
		case thumb:
			return nil, rpc.BadParam("a folder's file has no small copy: get it without thumb", "thumb")
		}
	}
	return s.Chunk(id, rel, thumb, offset)
}

// Chunk is attachment.get's answer: one chunk of attachment id from offset, of its file rel when it is a folder ("" for its own
// bytes), of its small copy for thumb.
func (s *Store) Chunk(id, rel string, thumb bool, offset int64) (map[string]any, error) {
	var g *GetOut
	var err error
	if rel != "" {
		g, err = s.GetFile(id, rel, offset)
	} else {
		g, err = s.Get(id, thumb, offset)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"mime": g.Mime, "bytes": g.Bytes, "offset": g.Start, "data": g.Data, "done": g.Done}, nil
}

func (s *Store) files(_ *rpc.Conn, p map[string]any) (any, error) {
	id, ok := p["id"].(string)
	if !ok || !ValidID(id) {
		return nil, rpc.BadParam("id is an attachment id", "id")
	}
	list, err := s.Files(id)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(list))
	for i, f := range list {
		out[i] = f.Map()
	}
	return map[string]any{"files": out}, nil
}
