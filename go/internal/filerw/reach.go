package filerw

import (
	"errors"
	"io/fs"
	"path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/handline/handline/go/internal/fileon"
	kitpaths "github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
)

var (
	// loginNames are files that hold an account's login, refused also with a suffix after a dot.
	loginNames = []string{".credentials.json", ".claude.json", "auth.json"}
	// keyNames and keyEndings are files that hold keys or env values; keyDirs are folders that hold them.
	keyNames   = []string{".npmrc", ".netrc", ".git-credentials", ".pgpass", ".pypirc"}
	keyStarts  = []string{".env", "id_rsa", "id_ed25519", "id_ecdsa", "id_dsa"}
	keyEndings = []string{".pem", ".key", ".p12", ".pfx", ".jks", ".keystore"}
	keyDirs    = []string{".ssh", ".aws", ".gnupg", ".kube", ".docker"}
	// homeDirs are the Handline home's folders that hold accounts' logins and sessions, and copies of the board.
	homeDirs = []string{"accounts", "backups"}
)

// fold is s with each letter as the file system matches it whatever its case: the smallest rune of its case orbit, so the long s (ſ)
// reads as s, as a case-insensitive volume opens it.
func fold(s string) string {
	return strings.Map(func(r rune) rune {
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return unicode.ToLower(least)
	}, s)
}

// homeSecret is whether rel, a path inside the Handline home, holds logins, sessions or the board: an account's folder, a backup, a
// database, or an agent's browser profile.
func homeSecret(rel string) bool {
	parts := strings.Split(fold(rel), "/")
	for _, d := range homeDirs {
		if parts[0] == d {
			return true
		}
	}
	if len(parts) > 2 && parts[0] == "agents" && parts[2] == "browser" {
		return true
	}
	return strings.Contains(parts[len(parts)-1], ".sqlite")
}

// secret is whether p, a slash path, names a file that holds a login, a key or env values, or a file in a folder that holds them.
func secret(p string) bool {
	parts := strings.Split(fold(p), "/")
	for _, dir := range parts[:len(parts)-1] {
		for _, d := range keyDirs {
			if dir == d {
				return true
			}
		}
	}
	name := parts[len(parts)-1]
	for _, n := range loginNames {
		if name == n || strings.HasPrefix(name, n+".") {
			return true
		}
	}
	for _, n := range keyNames {
		if name == n {
			return true
		}
	}
	for _, s := range keyStarts {
		if strings.HasPrefix(name, s) {
			return true
		}
	}
	for _, s := range keyEndings {
		if strings.HasSuffix(name, s) {
			return true
		}
	}
	return false
}

// SecretPath reports whether a path names a file that the file read methods keep private.
func SecretPath(p string) bool { return secret(p) }

// reach is the folder a path opens under and the path inside it, by the one rule every file method keeps: a path opens only inside the
// workspaces' folders, their worktrees and the Handline home, judged on its real location on the machine it is on, and never one that
// holds a login, key or env values. A relative path is the agent's worktree's, which opens for it too; an absolute or ~/ one needs no
// agent.
func (e *Env) reach(agent, given string) (dir, rel string, err error) {
	if err := checkPath(given); err != nil {
		return "", "", err
	}
	full, own := e.absolute(given), ""
	if full == "" {
		if agent == "" {
			return "", "", rpc.BadParam("agent is the agent whose worktree a relative path is in", "agent")
		}
		wt, err := e.worktree(agent)
		if err != nil {
			return "", "", err
		}
		full, own = path.Join(wt, given), wt
	}
	if secret(given) {
		return "", "", denied(given + " holds a login or key")
	}
	real, err := realOf(path.Dir(full))
	if err != nil {
		return "", "", failed(err, denied(given+" is outside the workspace folders"))
	}
	real = path.Join(real, path.Base(full)) // the file itself is not followed: a link there is refused where it is opened
	root, err := e.rootOf(real, own)
	if err != nil {
		return "", "", err
	}
	if root == "" || inside(real, filepath.ToSlash(filepath.Dir(protected.RootFor(e.Home)))) {
		return "", "", denied(given + " is outside the workspace folders")
	}
	rel = strings.TrimPrefix(real, root+"/")
	if secret(rel) || e.inHome(real) {
		return "", "", denied(given + " holds a login or key")
	}
	return root, rel, nil
}

// realOf is p with its links resolved on the machine it is on; the part of it not there yet, which holds no link, is kept as it is.
func realOf(p string) (string, error) {
	real, err := fileon.Real(p)
	if err == nil || fileon.IsUnreachable(err) || !errors.Is(err, fs.ErrNotExist) || p == "/" {
		return filepath.ToSlash(real), err
	}
	up, err := realOf(path.Dir(p))
	if err != nil {
		return "", err
	}
	return path.Join(up, path.Base(p)), nil
}

// inHome is whether real is a place in the Handline home that holds logins, sessions or the board.
func (e *Env) inHome(real string) bool {
	if e.Home == "" {
		return false
	}
	for _, h := range []string{filepath.ToSlash(e.Home), realPath(e.Home)} {
		if inside(real, h) && homeSecret(strings.TrimPrefix(real, h+"/")) {
			return true
		}
	}
	return false
}

// rootOf is the open folder real is inside, "" for none; own is the agent's worktree a relative path was given in, "" for none. A
// folder whose path real starts with holds no link, so it is its own real path; the others are resolved only when none matched so. A
// folder that is / or holds the user's home opens nothing: it would open every secret place.
func (e *Env) rootOf(real, own string) (string, error) {
	roots := []string{}
	if own != "" {
		roots = append(roots, own)
	}
	if e.Home != "" {
		roots = append(roots, e.Home)
	}
	if e.Folders != nil {
		more, err := e.Folders()
		if err != nil {
			return "", err
		}
		roots = append(roots, more...)
	}
	home := filepath.ToSlash(kitpaths.UserHome())
	wide := func(r string) bool { return r == "/" || r == home || inside(home, r) }
	for _, r := range roots {
		if r = path.Clean(filepath.ToSlash(r)); path.IsAbs(r) && !wide(r) && inside(real, r) {
			return r, nil
		}
	}
	for _, r := range roots {
		if rr, err := fileon.Real(r); err == nil && !wide(filepath.ToSlash(rr)) && inside(real, filepath.ToSlash(rr)) {
			return filepath.ToSlash(rr), nil
		}
	}
	return "", nil
}

// inside is whether p is under folder root, not root itself.
func inside(p, root string) bool {
	return strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/")
}
