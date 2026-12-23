// Package lentrun is the git of a command run on a lent Mac for a session on the main computer: the main computer takes its worktree
// as one commit and sends the runner what its scratch clone lacks as a bundle; the runner checks that commit out, and after the command
// gives back what it changed in files git does not ignore, as a patch the main computer applies to the worktree.
package lentrun

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/gitrun"
)

// Ref is where a sent commit is named: in the main computer's repo only while its bundle is made, in a runner's clone for as long as
// it is among the Kept newest, so the next bundle leaves out what the clone has.
const Ref = "refs/handline-run/"

// Kept is how many sent commits a runner's clone keeps named.
const Kept = 16

// gitLimit is how long one git step may take: a first bundle of a large repo is the slowest.
const gitLimit = 10 * time.Minute

// key is a short name for s that is the same each time.
func key(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:8])
}

// git runs git in dir with env added, its output to out when out is set; the answer is its output otherwise, trimmed.
func git(dir string, env []string, out io.Writer, args ...string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), gitLimit)
	defer cancel()
	cmd := gitrun.Command(ctx, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), append(env, "LC_ALL=C", "GIT_TERMINAL_PROMPT=0")...)
	var buf, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &errb
	if out != nil {
		cmd.Stdout = out
	}
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", args[0], err, strings.TrimSpace(errb.String()))
	}
	return strings.TrimSpace(buf.String()), nil
}

// Top is the top of the worktree dir is in, and dir's path under it ("." at the top).
func Top(dir string) (top, rel string, err error) {
	if top, err = git(dir, nil, nil, "rev-parse", "--show-toplevel"); err != nil {
		return "", "", err
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", "", err
	}
	if rel, err = filepath.Rel(top, real); err != nil || strings.HasPrefix(rel, "..") {
		return "", "", fmt.Errorf("%s is not under its worktree %s", dir, top)
	}
	return top, rel, nil
}

// Project is the key of the repo top belongs to, the same for each of its worktrees: a runner keeps one clone per key.
func Project(top string) (string, error) {
	common, err := git(top, nil, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", err
	}
	return key(common), nil
}

// treeOf is the tree of the worktree at dir as git add -A would stage it, written through a copy of its index (whose file stats spare
// hashing every file again).
func treeOf(dir string) (string, error) {
	return withIndex(dir, func(env []string, _ string) (string, error) {
		if _, err := git(dir, env, nil, "add", "-A", "."); err != nil {
			return "", err
		}
		return git(dir, env, nil, "write-tree")
	})
}

func withIndex(dir string, use func(env []string, scratch string) (string, error)) (string, error) {
	index, err := git(dir, nil, nil, "rev-parse", "--path-format=absolute", "--git-path", "index")
	if err != nil {
		return "", err
	}
	tmp, err := os.MkdirTemp("", "hlrun")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(tmp)
	own := filepath.Join(tmp, "index")
	if b, err := os.ReadFile(index); err == nil {
		if err := os.WriteFile(own, b, 0o600); err != nil {
			return "", err
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	return use([]string{"GIT_INDEX_FILE=" + own}, tmp)
}

// Bundle writes to file what tips need that none of have holds, from the repo at top, and says whether there was anything to send; a
// have this repo does not hold is left out of the reckoning. Each tip the clone lacks is named under Ref there, so the next bundle
// leaves it out.
func Bundle(top string, tips, have []string, file string) (bool, error) {
	args := []string{"bundle", "create", "-q", file}
	var refs []string
	for i, tip := range tips {
		if slices.Contains(have, tip) || slices.Contains(tips[:i], tip) {
			continue
		}
		ref := Ref + key(file) + "-" + strconv.Itoa(i)
		if _, err := git(top, nil, nil, "update-ref", ref, tip); err != nil {
			return false, errors.Join(err, unname(top, refs))
		}
		refs = append(refs, ref)
	}
	defer func() { _ = unname(top, refs) }()
	if len(refs) == 0 {
		return false, nil
	}
	args = append(args, refs...)
	for _, h := range have {
		if _, err := git(top, nil, nil, "cat-file", "-e", h+"^{commit}"); err == nil {
			args = append(args, "^"+h)
		}
	}
	if _, err := git(top, nil, nil, args...); err != nil {
		if strings.Contains(err.Error(), "empty bundle") { // every object is in an ancestor of a have
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// unname takes the names Bundle gave its tips in the repo at top away again.
func unname(top string, refs []string) error {
	var errs []error
	for _, ref := range refs {
		_, err := git(top, nil, nil, "update-ref", "-d", ref)
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

// Clone is the scratch clone at dir, made empty when it is not there yet.
func Clone(dir string) error {
	if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
		return nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	_, err := git(dir, nil, nil, "init", "-q")
	return err
}

// Have is the commits the clone at dir keeps named, its base's branches too (SetBase), each once, for the main computer to leave out of
// its next bundle.
func Have(dir string) ([]string, error) {
	out, err := git(dir, nil, nil, "for-each-ref", "--format=%(objectname)", Ref, "refs/heads/", "refs/remotes/origin/")
	if err != nil || out == "" {
		return nil, err
	}
	var have []string
	for _, sha := range strings.Split(out, "\n") {
		if !slices.Contains(have, sha) {
			have = append(have, sha)
		}
	}
	return have, nil
}

// Fetch takes bundle into the clone at dir. Reclamation waits until the run has checked out its commit.
func Fetch(dir, bundle string) error {
	_, err := git(dir, nil, nil, gitrun.WithoutAutoMaintenance("fetch", "-q", bundle, "+"+Ref+"*:"+Ref+"*")...)
	return err
}

// Prune keeps the Kept newest snapshot refs and reclaims unreachable objects. The runner holds the clone lock.
func Prune(dir string) error {
	out, err := git(dir, nil, nil, "for-each-ref", "--sort=-creatordate", "--format=%(refname)", Ref)
	if err != nil {
		return err
	}
	refs := strings.Split(out, "\n")
	if len(refs) <= Kept {
		return nil
	}
	if err := unname(dir, refs[Kept:]); err != nil {
		return err
	}
	// This clone is disposable. Its refs and current checkout keep the objects the next run can use.
	_, err = git(dir, nil, nil, "-c", "gc.reflogExpire=now", "-c", "gc.reflogExpireUnreachable=now",
		"-c", "gc.cruftPacks=false", "gc", "--prune=now")
	return err
}

// Checkout puts the clone at dir at commit exactly: what git tracks as it holds it, and no untracked file git does not ignore. Ignored
// files (installed packages, build caches) stay for the next run. A snapshot commit is checked out as its parent, the agent's own HEAD,
// with the snapshot as uncommitted changes, so a check there judges what it would judge at home.
func Checkout(dir, commit string) error {
	if _, err := git(dir, nil, nil, "checkout", "-q", "--force", "--detach", commit); err != nil {
		return err
	}
	if _, err := git(dir, nil, nil, "clean", "-fdq"); err != nil {
		return err
	}
	subject, err := git(dir, nil, nil, "log", "-1", "--format=%s%n%P", "HEAD")
	if err != nil {
		return err
	}
	// Only Snapshot's commit has this subject and one parent; the agent's own HEAD, which a clean worktree runs at, is left as it is.
	if lines := strings.Split(subject, "\n"); lines[0] == snapshotMessage && len(lines) == 2 && len(strings.Fields(lines[1])) == 1 {
		if _, err := git(dir, nil, nil, "reset", "-q", "--mixed", "HEAD^"); err != nil {
			return err
		}
	}
	return nil
}

// Mark is the tree of the clone at dir as it is now, to tell later what a run changed.
func Mark(dir string) (string, error) { return treeOf(dir) }

// Changes writes to file the patch from tree before to the clone at dir now, binary files included, and is how many files it changes.
func Changes(dir, before, file string) (int, error) {
	after, err := treeOf(dir)
	if err != nil {
		return 0, err
	}
	names, err := git(dir, nil, nil, "diff-tree", "-r", "--name-only", "--no-renames", before, after)
	if err != nil || names == "" {
		return 0, errors.Join(err, os.WriteFile(file, nil, 0o600))
	}
	f, err := os.Create(file)
	if err != nil {
		return 0, err
	}
	// plumbing, with each option its user config could change set: the patch is read by another machine's git apply
	_, err = git(dir, nil, f, "diff-tree", "-r", "-p", "--binary", "--full-index", "--no-color", "--no-ext-diff", "--no-textconv",
		"--src-prefix=a/", "--dst-prefix=b/", before, after)
	if err = errors.Join(err, f.Close()); err != nil {
		return 0, err
	}
	return strings.Count(names, "\n") + 1, nil
}

// Apply applies the patch in file to the worktree at top, leaving its index alone.
func Apply(top, file string) error {
	if st, err := os.Stat(file); err != nil || st.Size() == 0 {
		return err
	}
	_, err := git(top, nil, nil, "apply", "--binary", "--whitespace=nowarn", file)
	return err
}

// Keep copies the patch in file into the git folder of the worktree at top, where it stays for a person to apply by hand, and is its
// path.
func Keep(top, file string) (string, error) {
	kept, err := git(top, nil, nil, "rev-parse", "--path-format=absolute", "--git-path", "handline-run.patch")
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	return kept, os.WriteFile(kept, b, 0o600)
}

// Blob is the blob path is at commit in the repo at dir, "" when commit has no such file.
func Blob(dir, commit, path string) string {
	out, err := git(dir, nil, nil, "rev-parse", "--verify", "-q", commit+":"+path)
	if err != nil {
		return ""
	}
	return out
}
