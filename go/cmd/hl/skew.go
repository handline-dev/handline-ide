package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/version"
)

// quietVerbs say nothing of a build skew: a hook's and a launch's stderr is no one's to read, so the day's line is not spent
// there, and version prints both builds itself.
var quietVerbs = map[string]bool{"hook": true, "launch": true, "version": true}

// watchSkew has c say on w, once a day for each caller, that this hl and the daemon are different builds. It refuses nothing.
func watchSkew(c *hlclient.Client, verb string, w io.Writer) {
	if quietVerbs[verb] {
		return
	}
	c.OnHello = func(daemon string) {
		if sameBuild(version.Sha, daemon) {
			return
		}
		who := os.Getenv("HANDLINE_AGENT")
		if who == "" {
			who = "person"
		}
		said := filepath.Join(c.Home, "run", "hl-skew", filepath.Base(who))
		today := time.Now().Format(time.DateOnly)
		if b, err := os.ReadFile(said); err == nil && string(b) == today {
			return
		}
		fmt.Fprintf(w, "hl: this hl is build %s and the daemon is %s, so output may be missing things; "+
			"the Handline app links ~/.local/bin/hl to its own hl when it starts (quit it and open it again)\n", version.Sha, daemon)
		if os.MkdirAll(filepath.Dir(said), 0o700) == nil {
			_ = os.WriteFile(said, []byte(today), 0o600) // unwritable: the line is said again
		}
	}
}

// sameBuild is whether two versions name one commit; true when either is unknown. A version is a sha, or a release's
// <version>+<sha>, either maybe -dirty.
func sameBuild(a, b string) bool {
	a, b = commitOf(a), commitOf(b)
	if a == "" || b == "" || a == "unknown" || b == "unknown" {
		return true
	}
	return min(len(a), len(b)) >= 7 && (strings.HasPrefix(a, b) || strings.HasPrefix(b, a))
}

func commitOf(v string) string {
	return strings.TrimSuffix(v[strings.LastIndex(v, "+")+1:], "-dirty")
}
