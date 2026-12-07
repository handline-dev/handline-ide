package fileon

import (
	"encoding/base64"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"

	"github.com/handline/handline/go/protocol/rpc"
)

// Serve is runner.file, the master's hand on the files of a folder here: dir is the folder, op what is done under it.
func Serve(p map[string]any) (any, error) {
	op, _ := p["op"].(string)
	dir, _ := p["dir"].(string)
	if !filepath.IsAbs(dir) {
		return nil, rpc.BadRequestError("dir is an absolute path", "dir", rpc.InvalidParams)
	}
	if op == "real" {
		real, err := filepath.EvalSymlinks(dir)
		if err != nil {
			return nil, rpc.NotFoundError(dir + " is not there")
		}
		return map[string]any{"path": real}, nil
	}
	r, err := os.OpenRoot(dir)
	if err != nil {
		return nil, rpc.NotFoundError(dir + " is gone")
	}
	defer r.Close()
	l := local{r}
	res, err := l.serve(op, p)
	if err != nil {
		if re := (*rpc.Error)(nil); errors.As(err, &re) {
			return nil, err
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil, rpc.NotFoundError(err.Error())
		}
		err = rpc.Refused(err.Error(), "file", "")
		return nil, err
	}
	return res, nil
}

func (l local) serve(op string, p map[string]any) (map[string]any, error) {
	rel, _ := p["rel"].(string)
	switch op {
	case "open":
		return map[string]any{}, nil
	case "lstat", "stat":
		stat := l.Lstat
		if op == "stat" {
			stat = l.Stat
		}
		info, err := stat(rel)
		if err != nil {
			return nil, err
		}
		return map[string]any{"info": infoToWire(info)}, nil
	case "lstat_all":
		rels, _ := p["rels"].([]any)
		if len(rels) > listChunk {
			return nil, rpc.BadRequestError("rels names at most "+strconv.Itoa(listChunk)+" paths", "rels", rpc.InvalidParams)
		}
		infos := make([]any, len(rels))
		for i, v := range rels {
			s, _ := v.(string)
			if info, err := l.Lstat(s); err == nil && s != "" {
				infos[i] = infoToWire(info)
			}
		}
		return map[string]any{"infos": infos}, nil
	case "read":
		off, err1 := strconv.ParseInt(str(p, "off"), 10, 64)
		n, err2 := strconv.ParseInt(str(p, "n"), 10, 64)
		if err1 != nil || err2 != nil || off < 0 || n < 0 || n > Chunk {
			return nil, rpc.BadRequestError("off and n are a piece of at most "+strconv.Itoa(Chunk)+" bytes", "n", rpc.InvalidParams)
		}
		b, info, err := l.readAt(rel, off, n)
		if err != nil {
			return nil, err
		}
		return map[string]any{"data": base64.StdEncoding.EncodeToString(b), "info": infoToWire(info)}, nil
	case "count":
		max, err := strconv.ParseInt(str(p, "max"), 10, 64)
		if err != nil || max < 0 {
			return nil, rpc.BadRequestError("max is a size in bytes", "max", rpc.InvalidParams)
		}
		c, err := l.Count(rel, max)
		if err != nil {
			return nil, err
		}
		return map[string]any{"added": strconv.FormatInt(c.Added, 10), "binary": c.Binary}, nil
	case "hash":
		h, err := l.Hash(rel)
		if err != nil {
			return nil, err
		}
		return map[string]any{"sha256": h}, nil
	case "put", "commit", "drop":
		return l.serveWrite(op, rel, p)
	}
	return nil, rpc.BadRequestError("op is not one runner.file knows: "+op, "op", rpc.InvalidParams)
}

// serveWrite is a write's ops: put a piece beside the file, rename it over the file, or drop it.
func (l local) serveWrite(op, rel string, p map[string]any) (map[string]any, error) {
	switch op {
	case "put":
		b, err := base64.StdEncoding.DecodeString(str(p, "data"))
		if err != nil || len(b) > Chunk {
			return nil, rpc.BadRequestError("data is base64 of at most "+strconv.Itoa(Chunk)+" bytes", "data", rpc.InvalidParams)
		}
		mode, err := strconv.ParseUint(str(p, "mode"), 8, 32)
		if err != nil || mode > 0o777 {
			return nil, rpc.BadRequestError("mode is a file's permission bits, in octal", "mode", rpc.InvalidParams)
		}
		first, _ := p["first"].(bool)
		if first {
			l.sweep(rel)
		}
		return accepted(l.put(piece{tmp: rel, body: b, first: first, mode: fs.FileMode(mode)}))
	case "commit":
		return accepted(l.commit(rel, str(p, "to")))
	}
	return accepted(l.r.Remove(rel))
}

func str(p map[string]any, k string) string { s, _ := p[k].(string); return s }

func accepted(err error) (map[string]any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]any{"accepted": true}, nil
}
