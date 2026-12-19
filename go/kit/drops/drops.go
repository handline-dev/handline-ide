// Package drops keeps the files a person drops on a shell or command window that runs on another machine than their app: each is
// uploaded in chunks to the machine of that window and kept in the drops folder of its protected store, which no agent's session may
// read (sessiontoken HiddenFolders), under its own name. A window's drops go when the window closes or its command ends.
package drops

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/handline/handline/go/kit/atomicfile"
	"github.com/handline/handline/go/kit/policy"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/kit/textsafe"
)

// NS is the protected store's folder of drops.
const NS = "drops"

const (
	MaxBytes  = 100 << 20 // bytes of one dropped file
	MaxChunk  = 512 << 10 // bytes of file in one chunk
	MaxName   = 128       // characters of a file name kept
	MaxMasked = 64 << 10  // bytes of a drop masked in a run's output; a larger one is data, not a key
	UploadTTL = policy.UploadOpen
)

// Chunk is one piece of a dropped file: the first, at offset 0, has no Upload and opens one.
type Chunk struct {
	Name   string
	Bytes  int64
	Offset int64
	Upload string
	Data   []byte
}

// Out is where an upload stands: Path once the file is whole.
type Out struct {
	Upload   string
	Received int64
	Path     string
}

// Error is a refusal: a bad Field of the chunk, the size Limit, or an Unknown upload. Received is what the upload holds when the offset
// was not there.
type Error struct {
	Field    string
	Limit    bool
	Unknown  bool
	Received int64
	Message  string
}

func (e *Error) Error() string { return e.Message }

func bad(field, msg string) error { return &Error{Field: field, Message: msg} }

// Store is one machine's drops folder.
type Store struct {
	Dir string
	Now func() time.Time
	mu  sync.Mutex
}

// New is the drops folder of the protected store at root.
func New(root string) *Store { return &Store{Dir: filepath.Join(root, NS)} }

func (s *Store) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// upload is the sidecar of a drop, kept beside its folder: what has arrived is the size of its part file.
type upload struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// windowDir is the folder of handle's drops; a handle is hex in the folder's name, so any handle is a plain name and comes back whole.
func (s *Store) windowDir(handle string) string {
	return filepath.Join(s.Dir, hex.EncodeToString([]byte(handle)))
}

// Name is name as kept: no folder, no unprintable character, at most MaxName characters, never a dot file's dots alone.
func Name(name string) string {
	if i := strings.LastIndexAny(name, `/\`); i >= 0 {
		name = name[i+1:]
	}
	name = strings.TrimSpace(textsafe.Oneline(name))
	if utf8.RuneCountInString(name) > MaxName {
		name = string([]rune(name)[:MaxName])
	}
	if name == "." || name == ".." {
		return ""
	}
	return name
}

// Size is n bytes as a person reads it.
func Size(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(n)/(1<<10))
	}
	return fmt.Sprintf("%d bytes", n)
}

func validID(id string) bool {
	if len(id) != 16 {
		return false
	}
	_, err := hex.DecodeString(id)
	return err == nil
}

// Put takes one chunk of a file dropped on handle's window. The file is kept in a folder of its own, so two drops of one name never meet.
func (s *Store) Put(handle string, in Chunk) (*Out, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if handle == "" {
		return nil, bad("terminal", "terminal is a handle")
	}
	if len(in.Data) > MaxChunk {
		return nil, bad("data", fmt.Sprintf("a chunk is at most %d KiB of file", MaxChunk>>10))
	}
	wd := s.windowDir(handle)
	id := in.Upload
	if id == "" {
		var err error
		if id, err = s.open(wd, in); err != nil {
			return nil, err
		}
	} else if !validID(id) {
		return nil, bad("upload", "upload is an upload id")
	}
	up, err := readUpload(filepath.Join(wd, id+".json"))
	if err != nil {
		return nil, &Error{Unknown: true, Message: "no such upload (it was finished, has expired, or its window closed): " + id}
	}
	part := filepath.Join(wd, id+".part")
	st, err := os.Stat(part)
	if err != nil {
		return nil, &Error{Unknown: true, Message: "no such upload (it was finished, has expired, or its window closed): " + id}
	}
	have := st.Size()
	switch {
	case in.Bytes != up.Bytes:
		return nil, bad("bytes", "bytes is not what the upload began with")
	case in.Offset != have:
		return nil, &Error{Field: "offset", Received: have,
			Message: fmt.Sprintf("offset %d is not where the upload stands: it holds %d bytes", in.Offset, have)}
	case have+int64(len(in.Data)) > up.Bytes:
		s.drop(wd, id)
		return nil, bad("data", "the chunk runs past the end of the file")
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
	out := &Out{Upload: id, Received: have}
	if have < up.Bytes {
		return out, nil
	}
	if err := os.MkdirAll(filepath.Join(wd, id), 0o700); err != nil {
		return nil, err
	}
	path := filepath.Join(wd, id, up.Name)
	if err := os.Rename(part, path); err != nil {
		return nil, err
	}
	os.Remove(filepath.Join(wd, id+".json"))
	out.Path = path
	return out, nil
}

// open starts an upload into wd after the limits, and answers its id.
func (s *Store) open(wd string, in Chunk) (string, error) {
	name := Name(in.Name)
	switch {
	case name == "":
		return "", bad("name", "name is the file's name")
	case in.Offset != 0:
		return "", bad("offset", "a first chunk starts at offset 0")
	case in.Bytes < 1:
		return "", bad("bytes", "an empty file is not dropped: bytes is the size of the whole file")
	case in.Bytes > MaxBytes:
		return "", &Error{Limit: true, Message: fmt.Sprintf("%s is %s: a dropped file is at most %s", name, Size(in.Bytes), Size(MaxBytes))}
	}
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b[:])
	if err := os.MkdirAll(wd, 0o700); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(wd, id+".part"), nil, 0o600); err != nil {
		return "", err
	}
	side, err := json.Marshal(upload{Name: name, Bytes: in.Bytes})
	if err == nil {
		err = atomicfile.Write(filepath.Join(wd, id+".json"), string(side))
	}
	if err != nil {
		os.Remove(filepath.Join(wd, id+".part"))
		return "", err
	}
	return id, nil
}

func (s *Store) drop(wd, id string) {
	os.Remove(filepath.Join(wd, id+".json"))
	os.Remove(filepath.Join(wd, id+".part"))
	os.RemoveAll(filepath.Join(wd, id))
}

// Remove removes every drop of handle's window.
func (s *Store) Remove(handle string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return os.RemoveAll(s.windowDir(handle))
}

// Handles is the windows that have drops kept here.
func (s *Store) Handles() []string {
	entries, _ := os.ReadDir(s.Dir)
	var out []string
	for _, e := range entries {
		if h, err := hex.DecodeString(e.Name()); err == nil && e.IsDir() && len(h) > 0 {
			out = append(out, string(h))
		}
	}
	return out
}

// Sweep removes the drops of each window open does not say is open still, and each upload no chunk reached within UploadTTL. open is asked only when there are drops; nil from it says it cannot tell, and nothing is removed for a window.
func (s *Store) Sweep(open func() map[string]bool) {
	handles := s.Handles()
	if len(handles) == 0 {
		return
	}
	alive := open()
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, h := range handles {
		wd := s.windowDir(h)
		if alive != nil && !alive[h] {
			os.RemoveAll(wd)
			continue
		}
		sides, _ := filepath.Glob(filepath.Join(wd, "*.json"))
		for _, p := range sides {
			last := time.Time{}
			if st, err := os.Stat(strings.TrimSuffix(p, ".json") + ".part"); err == nil {
				last = st.ModTime()
			}
			if now.Sub(last) > UploadTTL {
				s.drop(wd, strings.TrimSuffix(filepath.Base(p), ".json"))
			}
		}
	}
}

// Files is the whole files dropped on handle's window, by name to path; two of one name are told apart by their folder.
func (s *Store) Files(handle string) map[string]string {
	wd := s.windowDir(handle)
	dirs, _ := os.ReadDir(wd)
	out := map[string]string{}
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(wd, d.Name()))
		for _, f := range files {
			if f.Type().IsRegular() {
				name := f.Name()
				if _, taken := out[name]; taken {
					name = d.Name() + "/" + name
				}
				out[name] = filepath.Join(wd, d.Name(), f.Name())
			}
		}
	}
	return out
}

// Mask is rows with the text of each file dropped on handle's window masked (secrets.Masked), so a command that prints one shows the
// agent told of its run nothing of it. A file over MaxMasked, or one of blanks only, has nothing a mask could match well, and is left.
func (s *Store) Mask(handle string, rows []string) []string {
	files := map[string]string{}
	for name, p := range s.Files(handle) {
		if st, err := os.Stat(p); err != nil || st.Size() > MaxMasked {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && strings.TrimSpace(string(b)) == "" {
			continue
		}
		files[name] = p
	}
	// a drop is made after the run began, and its text could not be printed before it was there
	return secrets.Masked(rows, files, math.MaxInt64)
}

// readUpload is the sidecar at path.
func readUpload(path string) (upload, error) {
	var up upload
	b, err := os.ReadFile(path)
	if err == nil {
		err = json.Unmarshal(b, &up)
	}
	return up, err
}

// As is err as a refusal of this package, nil for any other error.
func As(err error) *Error {
	var e *Error
	if errors.As(err, &e) {
		return e
	}
	return nil
}
