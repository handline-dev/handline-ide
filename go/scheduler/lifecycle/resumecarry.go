package lifecycle

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

var sessionName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// carrySession brings the conversation sid, the one a resume names, into acct's config when another account holds a newer copy. A move or a restart
// can put an agent on another account, and claude finds a session only in the config it runs with: without the copy the resume fails
// with "No conversation found", and after a move back it would resume the copy left there, without what was said since. Saved nowhere,
// it is left to claude to refuse.
func carrySession(home, acct, sid string) error {
	to, err := team.AccountConfigDir(home, acct)
	if !sessionName.MatchString(sid) || err != nil {
		return nil
	}
	here := sessionIn(to, sid)
	newest, newestAt := here, modTime(here)
	for _, other := range paths.ListAccounts(home) {
		from, err := team.AccountConfigDir(home, other)
		if other == acct || err != nil {
			continue
		}
		if file := sessionIn(from, sid); file != "" && modTime(file).After(newestAt) {
			newest, newestAt = file, modTime(file)
		}
	}
	if newest == here {
		return nil
	}
	project := filepath.Join(to, "projects", filepath.Base(filepath.Dir(newest)))
	if err := copyFile(newest, filepath.Join(project, sid+".jsonl")); err != nil {
		return err
	}
	// its subagents' transcripts and tool results, when it has any
	if dir := strings.TrimSuffix(newest, ".jsonl"); isDir(dir) {
		return copyTree(dir, filepath.Join(project, sid))
	}
	return nil
}

// sessionIn is <config>/projects/<project>/<sid>.jsonl when it exists, else "".
func sessionIn(config, sid string) string {
	m, _ := filepath.Glob(filepath.Join(config, "projects", "*", sid+".jsonl"))
	if len(m) == 0 {
		return ""
	}
	return m[0]
}

func modTime(p string) time.Time {
	fi, err := os.Stat(p)
	if p == "" || err != nil {
		return time.Time{}
	}
	return fi.ModTime()
}

func isDir(p string) bool {
	fi, err := os.Lstat(p)
	return err == nil && fi.IsDir()
}

func copyTree(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(from, p)
		switch {
		case d.IsDir():
			return os.MkdirAll(filepath.Join(to, rel), 0o700)
		case d.Type().IsRegular(): // a link is not followed out of the account's tree
			return copyFile(p, filepath.Join(to, rel))
		}
		return nil
	})
}

// copyFile replaces to with from's content whole: written beside it and renamed, so a copy cut short never stands as the file.
func copyFile(from, to string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(filepath.Dir(to), "."+filepath.Base(to)+".*")
	if err != nil {
		return err
	}
	defer os.Remove(out.Name())
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), to)
}
