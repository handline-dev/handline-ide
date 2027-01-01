// Package workbundle makes and takes the commits of a claim as git bundles, in pieces: the bytes a copy of a task's work between the
// team's own machines (workcopy) sends, and the mirror a shared machine keeps of them. Nothing here talks to a remote.
package workbundle

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Chunk bounds the data one answer carries, base64 in JSON well under the link's frame (rpc.MaxLineBytes): the same bound as the board's
// copy.
const Chunk = 512 << 10

// Limit is how long one git command of a copy may take; a bundle of a first pull can be a whole history.
const Limit = 10 * time.Minute

// abandoned is how old a file of a served bundle is when no transfer can still want it.
const abandoned = 24 * time.Hour

// Answer is one piece of a bundle: the object name rev stood at when the bundle was made, the bundle's whole size, and the piece at the
// offset asked for. A bundle of nothing the other side lacks has Size 0.
type Answer struct {
	SHA  string `json:"sha"`
	Size int64  `json:"size"`
	Data []byte `json:"data,omitempty"`
}

// ObjectName says whether s is a full git object name, in SHA-1 or SHA-256 form.
func ObjectName(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// Serve is one piece of the bundle of rev in the repository at folder, less what the one asking holds (have, the commits it names;
// those this repository does not know are left out, as it cannot subtract them). At offset 0 the bundle is made into dir, named by
// who asked, folder and rev; each piece reads it from there, and the last removes it. rev is a ref or HEAD. who tells apart the transfers
// that may run at once: two of one name would remove each other's bundle.
func Serve(dir, who, folder, rev string, have []string, offset int64) (Answer, error) {
	file := filepath.Join(dir, "serve-"+key(who, folder, rev)+".bundle")
	out := gitrun.RunTimeout(folder, Limit, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	if out.RC != 0 {
		return Answer{}, fmt.Errorf("%s has no commit at %s", folder, rev)
	}
	sha := strings.TrimSpace(out.Stdout)
	if offset == 0 {
		if err := makeBundle(dir, file, folder, rev, sha, have); err != nil {
			return Answer{}, err
		}
	}
	info, err := os.Stat(file)
	if errors.Is(err, os.ErrNotExist) {
		return Answer{SHA: sha}, nil // nothing the asker lacks
	}
	if err != nil {
		return Answer{}, err
	}
	a := Answer{SHA: sha, Size: info.Size()}
	if offset < 0 || offset > a.Size {
		return Answer{}, fmt.Errorf("offset %d is outside the %d bytes of the bundle", offset, a.Size)
	}
	f, err := os.Open(file)
	if err != nil {
		return Answer{}, err
	}
	defer f.Close()
	a.Data = make([]byte, min(Chunk, a.Size-offset))
	if _, err := f.ReadAt(a.Data, offset); err != nil && !errors.Is(err, io.EOF) {
		return Answer{}, err
	}
	if offset+int64(len(a.Data)) >= a.Size {
		os.Remove(file)
	}
	return a, nil
}

// ExportRef names the short-lived ref used to bundle an exact task claim commit.
func ExportRef(task, claim int64) string {
	return fmt.Sprintf("refs/handline/exports/%d-%d", task, claim)
}

// HandoffRef names the short-lived ref the main computer bundles a task's handed-off branch tip from, so a branch amended meanwhile cannot
// change what is sent.
func HandoffRef(task int64) string { return fmt.Sprintf("refs/handline/exports/handoff-%d", task) }

func makeBundle(dir, file, folder, rev, sha string, have []string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	os.Remove(file)
	removeAbandoned(dir)
	var excluded []string
	for _, h := range have {
		if !ObjectName(h) {
			continue
		}
		if h == sha {
			return nil // the asker holds the tip: nothing to send
		}
		if gitrun.RunTimeout(folder, Limit, "cat-file", "-e", h+"^{commit}").RC == 0 {
			excluded = append(excluded, "^"+h)
		}
	}
	// git writes under a lock file beside its target, which a killed git leaves behind: a name of this run's own never meets it
	tmp, err := os.CreateTemp(dir, "make-*.bundle")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Close(); err != nil {
		return err
	}
	out := gitrun.RunTimeout(folder, Limit, append([]string{"bundle", "create", tmp.Name(), rev}, excluded...)...)
	switch {
	case out.RC == 0:
		return os.Rename(tmp.Name(), file)
	case strings.Contains(out.Stderr, "empty bundle"): // every commit of rev is behind what the asker holds
		return nil
	}
	return fmt.Errorf("git bundle: %s", strings.TrimSpace(out.Stderr))
}

// removeAbandoned drops what transfers that stopped partway, and killed gits, left under dir: no later run writes those names again.
func removeAbandoned(dir string) {
	for _, pattern := range []string{"serve-*", "make-*"} {
		files, _ := filepath.Glob(filepath.Join(dir, pattern))
		for _, f := range files {
			if info, err := os.Stat(f); err == nil && time.Since(info.ModTime()) > abandoned {
				os.Remove(f)
			}
		}
	}
}

func key(parts ...string) string {
	h := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h[:8])
}

// Receiver collects the pieces of one bundle into a file under dir.
type Receiver struct {
	file string
	got  int64
}

// NewReceiver starts a bundle to be written as name under dir.
func NewReceiver(dir, name string) (*Receiver, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	file := filepath.Join(dir, "take-"+key(name)+".bundle")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		return nil, err
	}
	return &Receiver{file: file}, nil
}

// Offset is where the next piece starts.
func (r *Receiver) Offset() int64 { return r.got }

// Add appends the piece asked for at Offset; done says the bundle is whole (size is its size).
func (r *Receiver) Add(data []byte, size int64) (done bool, err error) {
	if len(data) > 0 {
		f, err := os.OpenFile(r.file, os.O_WRONLY|os.O_APPEND, 0o600)
		if err != nil {
			return false, err
		}
		_, werr := f.Write(data)
		if err := errors.Join(werr, f.Close()); err != nil {
			return false, err
		}
		r.got += int64(len(data))
	}
	if r.got > size || len(data) == 0 && r.got < size {
		return false, fmt.Errorf("a piece of a bundle came with %d of %d bytes", r.got, size)
	}
	return r.got == size, nil
}

// Close removes the file.
func (r *Receiver) Close() { os.Remove(r.file) }

// Take fetches the bundle in the receiver's file into the repository at repo as ref, to the commit sha the bundle was made of. A
// bundle of size 0 holds nothing: ref is set only when repo already has the commit.
func (r *Receiver) Take(repo, ref, rev, sha string) error {
	if r.got > 0 {
		out := gitrun.RunTimeout(repo, Limit, gitrun.WithoutAutoMaintenance("fetch", "--quiet", "--no-tags", "--no-write-fetch-head", r.file, "+"+rev+":"+ref)...)
		if out.RC != 0 {
			return fmt.Errorf("git fetch of the bundle: %s", strings.TrimSpace(out.Stderr))
		}
	} else if out := gitrun.RunTimeout(repo, Limit, "cat-file", "-e", sha+"^{commit}"); out.RC != 0 {
		return fmt.Errorf("%s does not hold %s and was sent nothing", repo, sha)
	}
	if out := gitrun.RunTimeout(repo, Limit, "update-ref", ref, sha); out.RC != 0 {
		return fmt.Errorf("git update-ref %s: %s", ref, strings.TrimSpace(out.Stderr))
	}
	return nil
}

// TakeCAS imports the bundle without changing ref, then updates it only from old.
func (r *Receiver) TakeCAS(repo, ref, rev, sha, old string) error {
	return r.TakeCASUntil(repo, ref, rev, sha, old, time.Now().Add(Limit))
}

// TakeCASUntil imports and updates the ref within the caller's deadline.
func (r *Receiver) TakeCASUntil(repo, ref, rev, sha, old string, deadline time.Time) error {
	remaining := func() time.Duration { return max(0, time.Until(deadline)) }
	if remaining() <= 0 {
		return fmt.Errorf("the bundle timed out")
	}
	if r.got > 0 {
		out := gitrun.RunTimeout(repo, remaining(), gitrun.WithoutAutoMaintenance("fetch", "--quiet", "--no-tags", "--no-write-fetch-head", r.file, rev)...)
		if out.RC != 0 {
			return fmt.Errorf("git fetch of the bundle: %s", strings.TrimSpace(out.Stderr))
		}
	} else if out := gitrun.RunTimeout(repo, remaining(), "cat-file", "-e", sha+"^{commit}"); out.RC != 0 {
		return fmt.Errorf("%s does not hold %s and was sent nothing", repo, sha)
	}
	if out := gitrun.RunTimeout(repo, remaining(), "update-ref", ref, sha, old); out.RC != 0 {
		return fmt.Errorf("git update-ref %s: %s", ref, strings.TrimSpace(out.Stderr))
	}
	return nil
}

// Receive asks for the pieces of one bundle until it is whole and returns it, with the commit the sender made it of. The caller takes it
// (Take) and closes it.
func Receive(dir, name string, ask func(offset int64) (Answer, error)) (*Receiver, string, error) {
	rcv, err := NewReceiver(dir, name)
	if err != nil {
		return nil, "", err
	}
	var sha string
	for {
		got, err := ask(rcv.Offset())
		if err != nil {
			rcv.Close()
			return nil, "", err
		}
		if !ObjectName(got.SHA) || sha != "" && got.SHA != sha {
			rcv.Close()
			return nil, "", fmt.Errorf("a piece of a bundle came for %q, not the commit it began with", got.SHA)
		}
		sha = got.SHA
		done, err := rcv.Add(got.Data, got.Size)
		if err != nil {
			rcv.Close()
			return nil, "", err
		}
		if done {
			return rcv, sha, nil
		}
	}
}

// AnswerOf reads the answer of a call that carried an Answer as JSON.
func AnswerOf(m map[string]any) (Answer, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return Answer{}, err
	}
	var a Answer
	return a, json.Unmarshal(b, &a)
}
