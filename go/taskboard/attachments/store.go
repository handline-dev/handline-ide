// Package attachments is the one way an image or file enters the daemon (chat, task texts, comments, screenshots).
package attachments

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

const (
	MaxImage      = 10 << 20  // bytes of one image
	MaxPerMessage = 20        // images on one message
	MaxChunk      = 512 << 10 // bytes of file in one chunk
	MaxOpen       = 60        // uploads open at once: a full message's go up together, from more than one box or device
	MaxUnsent     = 400 << 20 // bytes of uploads open and images no message names: a full message of the largest, twice
	MaxName       = 128       // characters of a file name kept
	UploadTTL     = policy.UploadOpen
	UnsentTTL     = policy.ImageUnsent
	KeepFor       = policy.ImageKept // after the message that names the image, or the last task that names it closes
)

// kinds are the image types checked by their first bytes, by the mime a client says and the extension the file is stored with. Every
// other file is kept as sent.
var kinds = map[string]string{"image/png": "png", "image/jpeg": "jpg", "image/gif": "gif", "image/webp": "webp"}

// mimePattern is the shape of a type a client may say: type/subtype, as the contract's Attachment.mime.
var mimePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*/[A-Za-z0-9][A-Za-z0-9!#$&^_.+-]*$`)

var idPattern = regexp.MustCompile(`^[0-9a-f]{16}$`)

// Info is the Attachment of the contract.
type Info struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Mime  string `json:"mime"`
	Bytes int64  `json:"bytes"`
	// Ending is the extension a file of another type than an image or Markdown is stored with (endingFor); not part of the contract.
	Ending string `json:"ending,omitempty"`
	// Width and Height are the picture's as drawn, from its header when it was put; 0 when it could not be read, or put before they were kept.
	Width  int `json:"width,omitempty"`
	Height int `json:"height,omitempty"`
	// Files is how many files a folder holds.
	Files int `json:"files,omitempty"`
	// Poster is the id of the image a video was sent with to show as its thumbnail (posters); a comment's file only.
	Poster string `json:"poster,omitempty"`
}

// Map is the Info as a member of a reply; width and height only when known.
func (i Info) Map() map[string]any {
	m := map[string]any{"id": i.ID, "name": i.Name, "mime": i.Mime, "bytes": i.Bytes}
	if i.Width > 0 && i.Height > 0 {
		m["width"], m["height"] = i.Width, i.Height
	}
	if i.IsFolder() {
		m["files"] = i.Files
	}
	return m
}

// Store is the attachments folder.
type Store struct {
	Dir string
	Now func() time.Time
	// Log says each file of a folder that was refused, and why; nil logs nothing.
	Log func(format string, a ...any)
	// Drop takes a chunk of a file dropped on a shell or command window (attachment.put's destination drop), on the machine the window
	// runs on; nil refuses every drop.
	Drop func(c *rpc.Conn, terminal string, in drops.Chunk) (map[string]any, error)
}

// New is the store under home.
func New(home string) *Store { return &Store{Dir: filepath.Join(home, "attachments"), Now: time.Now} }

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Store) sub(parts ...string) string {
	return filepath.Join(append([]string{s.Dir}, parts...)...)
}

// stored is the sidecar of a finished image.
type stored struct {
	Info
	ownedDraft
	Created int64 `json:"created"`
	Claimed int64 `json:"claimed,omitempty"` // when a message last named it
}

// upload is the sidecar of an unfinished one; what has arrived is the size of its part file.
type upload struct {
	ownedDraft
	Name    string `json:"name"`
	Mime    string `json:"mime"`
	Bytes   int64  `json:"bytes"`
	Created int64  `json:"created"`
	Folder  string `json:"folder,omitempty"` // the folder it goes in, at Rel
	Rel     string `json:"rel,omitempty"`
}

func (s *Store) ensure() error {
	for _, d := range []string{s.Dir, s.sub("uploads"), s.sub("meta"), s.sub("thumbs"), s.sub("removed")} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	return nil
}

func newID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b[:])
}

// ValidID is whether id has the shape of an AttachmentId.
func ValidID(id string) bool { return idPattern.MatchString(id) }

// Sniff is the mime the first bytes say, or "".
func Sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte("\xff\xd8\xff")):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF87a")), bytes.HasPrefix(b, []byte("GIF89a")):
		return "image/gif"
	case len(b) >= 12 && bytes.HasPrefix(b, []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")):
		return "image/webp"
	}
	return ""
}

// plausible is whether a file that has begun with b can still turn out to be mime: a refusal need not wait for the whole upload.
func plausible(b []byte, mime string) bool {
	sig := map[string][]string{"image/png": {"\x89PNG\r\n\x1a\n"}, "image/jpeg": {"\xff\xd8\xff"}, "image/gif": {"GIF87a", "GIF89a"}}[mime]
	if mime == "image/webp" {
		for i, want := range map[int]string{0: "RIFF", 8: "WEBP"} {
			if i < len(b) && !bytes.HasPrefix(b[i:], []byte(want[:min(len(want), len(b)-i)])) {
				return false
			}
		}
		return true
	}
	for _, p := range sig {
		n := min(len(p), len(b))
		if string(b[:n]) == p[:n] {
			return true
		}
	}
	return false
}

// FileName is name as shown: no folder, no unprintable character, at most MaxName characters.
func FileName(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(textsafe.Oneline(name))
	if utf8.RuneCountInString(name) > MaxName {
		name = string([]rune(name)[:MaxName])
	}
	return name
}

func writeJSON(path string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readJSON(path string, v any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, v)
}

func unknownUpload(id string) *rpc.Error {
	e := rpc.NotFoundError("no such upload (it was finished or has expired): " + id)
	e.Data = map[string]any{"what": "upload", "name": id}
	return e
}

func unknownImage(id string) *rpc.Error {
	e := rpc.NotFoundError("no such attachment (it was never put or has been removed): " + id)
	e.Data = map[string]any{"what": "attachment", "name": id}
	return e
}

func limit(reason string) *rpc.Error { return rpc.Refused(reason, "limit", "") }

// PutIn is attachment.put's parameters once their shapes are checked.
type PutIn struct {
	ownedDraft
	Name, Mime string
	Bytes      int64
	Offset     int64
	Upload     string
	Data       []byte
	// Folder and Rel are where in a folder the file goes; only on the first chunk.
	Folder, Rel string
}

// PutOut is the reply: the upload to name next, how much the daemon holds, and the Attachment once the file is whole.
type PutOut struct {
	Upload     string
	Received   int64
	Attachment *Info
}

// Put takes one chunk. A file of a folder that is refused is named in the refusal, by its path in the folder, and in the log.
func (s *Store) Put(q db.Q, in PutIn) (*PutOut, error) {
	rel := in.Rel
	if rel == "" && ValidID(in.Upload) { // read before the chunk: a refused upload is dropped
		var up upload
		if readJSON(s.sub("uploads", in.Upload+".json"), &up) == nil {
			rel = up.Rel
		}
	}
	out, err := s.putChunk(q, in)
	var e *rpc.Error
	if err == nil || !ValidRel(rel) || !errors.As(err, &e) { // a rel that is no path is refused as such, never echoed
		return out, err
	}
	if strings.HasPrefix(e.Message, unsentPrefix) {
		e.Message = rel + " " + e.Message
	} else {
		e.Message = rel + ": " + e.Message
	}
	if e.Data != nil && e.Data["reason"] != nil {
		e.Data["reason"] = e.Message
	}
	if s.Log != nil && (e.Data == nil || e.Data["field"] != "offset") { // an offset refused is a resume after a lost reply
		s.Log("  attachment: a folder's file %q was refused: %s", rel, e.Message)
	}
	return out, err
}

func (s *Store) putChunk(q db.Q, in PutIn) (*PutOut, error) {
	if err := s.ensure(); err != nil {
		return nil, err
	}
	if err := s.Sweep(q); err != nil {
		return nil, err
	}
	if len(in.Mime) > 100 || !mimePattern.MatchString(in.Mime) || in.Mime == FolderMime {
		return nil, rpc.BadParam("mime is a type such as application/pdf; a folder is opened with attachment.folder", "mime")
	}
	// an empty file is taken only into a folder (a .gitkeep, an __init__.py), as one empty chunk
	if in.Bytes < 0 || in.Bytes == 0 && (in.Folder == "" || in.Upload != "") {
		return nil, rpc.BadParam("bytes is the size of the whole file", "bytes")
	}
	if len(in.Data) > MaxChunk {
		return nil, rpc.BadParam(fmt.Sprintf("a chunk is at most %d KiB of file", MaxChunk>>10), "data")
	}
	id := in.Upload
	if id == "" {
		if in.Offset != 0 {
			return nil, rpc.BadParam("a first chunk starts at offset 0", "offset")
		}
		if in.Folder != "" {
			if err := s.intoFolder(in.Folder, in.Rel); err != nil {
				return nil, err
			}
		}
		var err error
		if id, err = s.open(q, in); err != nil {
			return nil, err
		}
	} else if !ValidID(id) {
		return nil, rpc.BadParam("upload is an upload id", "upload")
	}
	var up upload
	if err := readJSON(s.sub("uploads", id+".json"), &up); err != nil {
		return nil, unknownUpload(id)
	}
	part := s.sub("uploads", id+".part")
	st, err := os.Stat(part)
	if err != nil {
		return nil, unknownUpload(id)
	}
	have := st.Size()
	if in.Bytes != up.Bytes {
		return nil, rpc.BadParam("bytes is not what the upload began with", "bytes")
	}
	if in.Offset != have {
		e := rpc.BadParam(fmt.Sprintf("offset %d is not where the upload stands: the daemon holds %d bytes", in.Offset, have), "offset")
		e.Data["received"] = have
		return nil, e
	}
	if have+int64(len(in.Data)) > up.Bytes {
		s.drop(id)
		return nil, rpc.BadParam("the chunk runs past the end of the file", "data")
	}
	f, err := os.OpenFile(part, os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, err
	}
	_, err = f.Write(in.Data)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return nil, err
	}
	have += int64(len(in.Data))
	head, err := readHead(part, 16)
	if err != nil {
		return nil, err
	}
	_, image := kinds[up.Mime]
	image = image && up.Folder == "" // a folder's files are kept as they are, whatever their type says
	if image && !plausible(head, up.Mime) {
		s.drop(id)
		return nil, rpc.BadParam("the file is not "+up.Mime+" by its first bytes", "data")
	}
	out := &PutOut{Upload: id, Received: have}
	if have < up.Bytes {
		return out, nil
	}
	if image && Sniff(head) != up.Mime {
		s.drop(id)
		return nil, rpc.BadParam("the file is not "+up.Mime+" by its first bytes", "data")
	}
	info, err := s.finish(id, up)
	if err != nil {
		return nil, err
	}
	out.Attachment = info
	return out, nil
}

func readHead(path string, n int) ([]byte, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	b := make([]byte, n)
	m, err := f.Read(b)
	if err != nil && m == 0 && n > 0 {
		if errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		return b[:0], nil
	}
	return b[:m], nil
}

// unsentPrefix opens the refusal of a folder's file over MaxUnsent, which reads on from the file's path.
const unsentPrefix = "is "

// open starts an upload, after the limits.
func (s *Store) open(q db.Q, in PutIn) (string, error) {
	if err := s.allowDraft(q, in.ownedDraft); err != nil {
		return "", err
	}
	if in.Bytes > MaxImage && in.Folder == "" { // a folder's file is held only to what waits unsent
		return "", limit(fmt.Sprintf("an image is at most %d MiB", MaxImage>>20))
	}
	unsent := int64(0)
	for _, p := range s.glob("uploads", "*.json") {
		var u upload
		if readJSON(p, &u) == nil {
			unsent += u.Bytes
		}
	}
	if s.openCount() >= MaxOpen {
		return "", limit(fmt.Sprintf("%d uploads are open already: send or wait for them", MaxOpen))
	}
	metas, _ := filepath.Glob(s.sub("meta", "*.json"))
	for _, p := range metas {
		var im stored
		if readJSON(p, &im) == nil && im.Claimed == 0 {
			unsent += im.Bytes
		}
	}
	if unsent+in.Bytes > MaxUnsent {
		if in.Folder != "" { // Put puts the file's path in front
			return "", limit(fmt.Sprintf("%s%s, and %s waits to send already: the files waiting to send hold at most %s", unsentPrefix,
				size(in.Bytes), size(unsent), size(MaxUnsent)))
		}
		return "", limit(fmt.Sprintf("more than %d MiB of images wait unsent", MaxUnsent>>20))
	}
	id := newID()
	if err := os.WriteFile(s.sub("uploads", id+".part"), nil, 0o600); err != nil {
		return "", err
	}
	up := upload{Name: FileName(in.Name), Mime: in.Mime, Bytes: in.Bytes, Created: s.now().Unix(), Folder: in.Folder, Rel: in.Rel, ownedDraft: in.ownedDraft}
	if err := writeJSON(s.sub("uploads", id+".json"), up); err != nil {
		os.Remove(s.sub("uploads", id+".part"))
		return "", err
	}
	return id, nil
}

func (s *Store) drop(id string) error {
	if err := removeFile(s.sub("uploads", id+".part")); err != nil {
		return err
	}
	return removeFile(s.sub("uploads", id+".json"))
}

func (s *Store) finish(uploadID string, up upload) (*Info, error) {
	if up.Folder != "" {
		return s.finishInto(uploadID, up)
	}
	id := newID()
	im := stored{Info: Info{ID: id, Name: up.Name, Mime: up.Mime, Bytes: up.Bytes}, Created: s.now().Unix(), ownedDraft: up.ownedDraft}
	if ext(up.Mime) == "" {
		head, err := readHead(s.sub("uploads", uploadID+".part"), 16)
		if err != nil {
			return nil, err
		}
		im.Ending = endingFor(up.Name, head)
	}
	if err := os.Rename(s.sub("uploads", uploadID+".part"), s.Path(im.Info)); err != nil {
		return nil, err
	}
	if _, image := kinds[im.Mime]; image {
		im.Width, im.Height = dimensions(s.Path(im.Info), im.Mime)
	}
	if err := writeJSON(s.sub("meta", id+".json"), im); err != nil {
		os.Remove(s.Path(im.Info))
		return nil, err
	}
	os.Remove(s.sub("uploads", uploadID+".json"))
	return &im.Info, nil
}

// Path is named by id, never by the name a client gave.
func (s *Store) Path(i Info) string {
	if i.IsFolder() {
		return s.sub(i.ID)
	}
	return s.sub(i.ID + "." + extOf(i))
}

// Lookup is the Attachment of id; not_found when it was never put or has been removed.
func (s *Store) Lookup(id string) (Info, error) {
	im, err := s.lookupStored(id)
	return im.Info, err
}

func (s *Store) lookupStored(id string) (stored, error) {
	var im stored
	if !ValidID(id) {
		return stored{}, rpc.BadParam("id is an attachment id", "id")
	}
	if err := readJSON(s.sub("meta", id+".json"), &im); err != nil {
		return stored{}, unknownImage(id)
	}
	if _, err := os.Stat(s.Path(im.Info)); err != nil {
		return stored{}, unknownImage(id)
	}
	return im, nil
}

// Claim records that a message names the images, which keeps them KeepFor from now, and answers their Attachments in order.
func (s *Store) Claim(ids []string) ([]Info, error) {
	out := make([]Info, 0, len(ids))
	metas := make([]stored, 0, len(ids))
	for _, id := range ids {
		im, err := s.lookupStored(id)
		if err != nil {
			return nil, err
		}
		out = append(out, im.Info)
		metas = append(metas, im)
	}
	for _, im := range metas {
		im.Claimed = s.now().Unix()
		if err := writeJSON(s.sub("meta", im.ID+".json"), im); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Sweep removes what has outlived its time: an upload not finished within UploadTTL, an image no message or task names after UnsentTTL,
// one a message names KeepFor after that message, and one a task names KeepFor after the last task naming it closed (never while one is
// open).
func (s *Store) Sweep(q db.Q) error {
	now := s.now()
	held, err := Held(q, now.Unix())
	if err != nil {
		return err
	}
	for _, p := range s.glob("uploads", "*.json") {
		var u upload
		if readJSON(p, &u) != nil || now.Sub(time.Unix(u.Created, 0)) > UploadTTL {
			s.drop(strings.TrimSuffix(filepath.Base(p), ".json"))
		}
	}
	for _, p := range s.glob("meta", "*.json") {
		var im stored
		if err := readJSON(p, &im); err != nil {
			continue
		}
		expired := now.Sub(time.Unix(im.Created, 0)) > UnsentTTL
		if from, ok := held[im.ID]; ok || im.Claimed != 0 {
			expired = now.Sub(time.Unix(max(im.Claimed, from), 0)) > KeepFor
		}
		if expired {
			s.remove(im.Info)
		}
	}
	for _, p := range s.glob("uploads", "*.part") { // a part whose sidecar is gone
		if _, err := os.Stat(strings.TrimSuffix(p, ".part") + ".json"); err != nil {
			os.Remove(p)
		}
	}
	return db.ClearExpiredMeta(q, discardedDraftPrefix, now.Unix())
}

func (s *Store) glob(dir, pattern string) []string {
	m, _ := filepath.Glob(s.sub(dir, pattern))
	return m
}

func (s *Store) remove(i Info) error {
	if i.IsFolder() {
		for _, p := range s.glob("uploads", "*.json") {
			var u upload
			if readJSON(p, &u) == nil && u.Folder == i.ID {
				if err := s.drop(strings.TrimSuffix(filepath.Base(p), ".json")); err != nil {
					return err
				}
			}
		}
	}
	if err := os.RemoveAll(s.Path(i)); err != nil {
		return err
	}
	if err := removeFile(s.sub("thumbs", i.ID+turnedThumb)); err != nil {
		return err
	}
	if err := removeFile(s.sub("thumbs", i.ID+".thumb")); err != nil {
		return err
	}
	return removeFile(s.sub("meta", i.ID+".json"))
}

func removeFile(path string) error {
	err := os.Remove(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
