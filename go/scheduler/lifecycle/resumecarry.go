package lifecycle

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	cli "github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/paths"
)

// resumeID is the session a launch is asked to resume: --resume <id>, --resume=<id> or -r <id>; "" when there is none.
func resumeID(extra []string) string {
	for i, x := range extra {
		if v, ok := strings.CutPrefix(x, "--resume="); ok {
			return v
		}
		if (x == "--resume" || x == "-r") && i+1 < len(extra) {
			return extra[i+1]
		}
	}
	return ""
}

var sessionName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// vendorResume spells the resume a launch is asked for (--resume <id>, --resume=<id> or -r <id>) the vendor's way, first, before the
// caller's other arguments; extra without one is returned as it is.
func vendorResume(drv cli.Agent, extra []string) []string {
	sid := resumeID(extra)
	if sid == "" {
		return extra
	}
	out := drv.ResumeArgv(sid)
	for i := 0; i < len(extra); i++ {
		switch x := extra[i]; {
		case x == "--resume" || x == "-r":
			i++
		case !strings.HasPrefix(x, "--resume="):
			out = append(out, x)
		}
	}
	return out
}

// carrySession brings the conversation sid into acct's config when another account holds a newer copy. A move or a restart can put an
// agent on another account, and the vendor's CLI finds a session only in the config it runs with: without the copy the resume fails
// ("No conversation found", "no rollout found for thread id"), and after a move back it would resume the copy left there, without what
// was said since. file is where the vendor keeps a session under a config; the copy goes to the same place under acct's. Saved
// nowhere, it is left to the CLI to refuse.
func carrySession(home, acct, sid string, file func(config, sid string) string) error {
	to, err := team.AccountConfigDir(home, acct)
	if !sessionName.MatchString(sid) || err != nil {
		return nil
	}
	here := file(to, sid)
	newest, newestAt, newestFrom := here, modTime(here), to
	for _, other := range paths.ListAccounts(home) {
		from, err := team.AccountConfigDir(home, other)
		if other == acct || err != nil {
			continue
		}
		if f := file(from, sid); f != "" && modTime(f).After(newestAt) {
			newest, newestAt, newestFrom = f, modTime(f), from
		}
	}
	if newest == here {
		return nil
	}
	_, err = placeSession(newestFrom, newest, to, sid)
	return err
}

// placeSession copies the session file src, kept under config from, into config to at the same place under it, its subagents' transcripts
// and tool results with it when it has any; the file it made is dest. src is left as it is.
func placeSession(from, src, to, sid string) (dest string, err error) {
	rel, err := filepath.Rel(from, src)
	if err != nil {
		return "", err
	}
	dest = filepath.Join(to, rel)
	if err := copyFile(src, dest); err != nil {
		return "", err
	}
	cli.ForgetTranscriptPath(to, sid)
	if dir := strings.TrimSuffix(src, ".jsonl"); isDir(dir) {
		return dest, copyTree(dir, strings.TrimSuffix(dest, ".jsonl"))
	}
	return dest, nil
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
