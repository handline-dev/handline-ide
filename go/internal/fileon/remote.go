package fileon

import (
	"encoding/base64"
	"errors"
	"fmt"
	"io/fs"
	"strconv"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

// Chunk bounds the bytes one runner.file call carries, base64 in JSON well under the link's message limit.
const Chunk = 512 << 10

// listChunk and listBytes bound the paths one lstat_all call names, and their length, well under the link's message limit with the
// facts its answer carries for each.
const (
	listChunk = 500
	listBytes = 128 << 10
)

// remote is a folder on another machine: each call opens it there again.
type remote struct {
	m   Machine
	dir string
}

func (t remote) call(op string, p map[string]any) (map[string]any, error) {
	if p == nil {
		p = map[string]any{}
	}
	p["op"], p["dir"] = op, t.dir
	return fileCall(t.m, p)
}

// fileCall is one runner.file call: a file not there there reads as fs.ErrNotExist, another answer as it is, and no answer (the link
// timed out or ended) as Unreachable.
func fileCall(m Machine, p map[string]any) (map[string]any, error) {
	got, err := m.File(p)
	var re *rpc.Error
	switch {
	case err == nil:
		return got, nil
	case errors.As(err, &re) && re.Code == "not_found":
		return nil, fmt.Errorf("%w: %s", fs.ErrNotExist, re.Message)
	case errors.As(err, &re) && re.RPCCode == rpc.NoSuchMethod: // a runner of an older Handline
		return nil, &Unreachable{errors.New("the machine of the folder runs a Handline too old to read its files: update it")}
	case errors.As(err, &re):
		return nil, err
	}
	return nil, &Unreachable{err}
}

func (t remote) stat(op, rel string) (Info, error) {
	got, err := t.call(op, map[string]any{"rel": rel})
	if err != nil {
		return Info{}, err
	}
	return infoFromWire(got["info"])
}

func (t remote) Lstat(rel string) (Info, error) { return t.stat("lstat", rel) }

func (t remote) Stat(rel string) (Info, error) { return t.stat("stat", rel) }

func (t remote) LstatAll(rels []string) ([]*Info, error) {
	out := make([]*Info, 0, len(rels))
	for len(rels) > 0 {
		part := listPart(rels)
		rels = rels[len(part):]
		got, err := t.call("lstat_all", map[string]any{"rels": part})
		if err != nil {
			return nil, err
		}
		list, _ := got["infos"].([]any)
		for i := range part {
			var in *Info
			if i < len(list) && list[i] != nil {
				if fi, ierr := infoFromWire(list[i]); ierr == nil {
					in = &fi
				}
			}
			out = append(out, in)
		}
	}
	return out, nil
}

// listPart is the first of rels one lstat_all call names: at most listChunk paths and listBytes of them.
func listPart(rels []string) []string {
	n, size := 0, 0
	for n < len(rels) && n < listChunk && (n == 0 || size+len(rels[n]) <= listBytes) {
		size += len(rels[n])
		n++
	}
	return rels[:n]
}

// readTries is how often a read in pieces starts again when the file changed between two of them.
const readTries = 3

func (t remote) Read(rel string, max int64) ([]byte, Info, error) {
	for range readTries {
		b, info, same, err := t.readOnce(rel, max)
		if err != nil || same {
			return b, info, err
		}
	}
	return nil, Info{}, &Unreachable{errors.New(rel + " kept changing while it was read: try again")}
}

func (t remote) ReadAt(rel string, off, n int64) ([]byte, Info, error) {
	return t.piece(rel, off, min(n, Chunk))
}

// piece is one read call: n bytes of rel from off, at most Chunk.
func (t remote) piece(rel string, off, n int64) ([]byte, Info, error) {
	got, err := t.call("read", map[string]any{"rel": rel, "off": strconv.FormatInt(off, 10), "n": strconv.FormatInt(n, 10)})
	if err != nil {
		return nil, Info{}, err
	}
	info, err := infoFromWire(got["info"])
	if err != nil {
		return nil, Info{}, err
	}
	s, ok := got["data"].(string)
	data, err := base64.StdEncoding.DecodeString(s)
	if !ok || err != nil {
		return nil, Info{}, &Unreachable{errWire}
	}
	return data, info, nil
}

// readOnce reads rel in pieces; same is false when a piece came from another file or the file changed between them.
func (t remote) readOnce(rel string, max int64) (b []byte, first Info, same bool, err error) {
	for off := int64(0); off < max; {
		n := min(int64(Chunk), max-off)
		data, info, err := t.piece(rel, off, n)
		if err != nil {
			return nil, Info{}, false, err
		}
		if off == 0 {
			first = info
		} else if !info.Same(first) {
			return nil, Info{}, false, nil
		}
		b = append(b, data...)
		off += int64(len(data))
		if int64(len(data)) < n {
			break
		}
	}
	return b, first, true, nil
}

func (t remote) Hash(rel string) (string, error) {
	got, err := t.call("hash", map[string]any{"rel": rel})
	if err != nil {
		return "", err
	}
	s, _ := got["sha256"].(string)
	if s == "" {
		return "", &Unreachable{errWire}
	}
	return s, nil
}

func (t remote) Count(rel string, max int64) (Lines, error) {
	got, err := t.call("count", map[string]any{"rel": rel, "max": strconv.FormatInt(max, 10)})
	if err != nil {
		return Lines{}, err
	}
	added, err := strconv.ParseInt(str(got, "added"), 10, 64)
	if err != nil {
		return Lines{}, &Unreachable{errWire}
	}
	binary, _ := got["binary"].(bool)
	return Lines{Added: added, Binary: binary}, nil
}

func (t remote) Replace(rel string, body []byte, mode fs.FileMode) error {
	tmp := tmpBeside(rel)
	for off, first := 0, true; first || off < len(body); first = false {
		part := body[off:min(len(body), off+Chunk)]
		if _, err := t.call("put", map[string]any{"rel": tmp, "data": base64.StdEncoding.EncodeToString(part), "first": first,
			"mode": strconv.FormatUint(uint64(mode.Perm()), 8)}); err != nil {
			_, _ = t.call("drop", map[string]any{"rel": tmp})
			return err
		}
		off += len(part)
	}
	_, err := t.call("commit", map[string]any{"rel": tmp, "to": rel})
	return err
}

func (remote) Close() error { return nil }

func infoToWire(i Info) map[string]any {
	return map[string]any{"mode": strconv.FormatUint(uint64(i.Mode), 10), "size": strconv.FormatInt(i.Size, 10),
		"mod": i.Mod.UTC().Format(time.RFC3339Nano), "dev": strconv.FormatUint(i.Dev, 10), "ino": strconv.FormatUint(i.Ino, 10),
		"links": strconv.FormatUint(i.Links, 10)}
}

var errWire = errors.New("the runner's answer is not a file's facts")

func infoFromWire(v any) (Info, error) {
	m, _ := v.(map[string]any)
	str := func(k string) string { s, _ := m[k].(string); return s }
	mode, err1 := strconv.ParseUint(str("mode"), 10, 32)
	size, err2 := strconv.ParseInt(str("size"), 10, 64)
	mod, err3 := time.Parse(time.RFC3339Nano, str("mod"))
	dev, err4 := strconv.ParseUint(str("dev"), 10, 64)
	ino, err5 := strconv.ParseUint(str("ino"), 10, 64)
	links, err6 := strconv.ParseUint(str("links"), 10, 64)
	if err := errors.Join(err1, err2, err3, err4, err5, err6); err != nil {
		return Info{}, &Unreachable{errWire}
	}
	return Info{Mode: fs.FileMode(mode), Size: size, Mod: mod, Dev: dev, Ino: ino, Links: links}, nil
}
