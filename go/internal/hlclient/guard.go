package hlclient

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/handline/handline/go/kit/paths"
)

// executable is this binary's path; a test swaps it.
var executable = os.Executable

// LiveRefusal is why this hl may not run against its home, "" when it may: a test reaching the live home; or a checkout other than the one the installed hl runs
// reaching it - a worktree's hl run by hand - unless HANDLINE_ALLOW_LIVE=1 says it is meant.
func LiveRefusal(home string) string {
	if !paths.IsLive(home) {
		return ""
	}
	if root, _ := paths.Getenv("TEST_ROOT"); root != "" {
		return "a test reached the real home: " + home
	}
	if allow, _ := paths.Getenv("ALLOW_LIVE"); allow == "1" {
		return ""
	}
	if exe, err := executable(); err == nil && isKeptBuild(exe, home) {
		return ""
	}
	here, installed := checkouts(home)
	if installed == "" || here == installed {
		return ""
	}
	return fmt.Sprintf("%s is not the checkout the installed hl runs, and the home is the live one (%s): "+
		"point HANDLINE_HOME at a scratch folder, or set HANDLINE_ALLOW_LIVE=1 to mean it", here, home)
}

// checkouts is the checkout this binary is built in (it lives at <checkout>/go/hl) and the one the installed hl runs:
// $HANDLINE_BIN unless that is this home's kept build, else the first hl on PATH (<checkout>/bin/hl). installed is "" when nothing is installed.
func checkouts(home string) (here, installed string) {
	if exe, err := executable(); err == nil {
		here = filepath.Dir(filepath.Dir(paths.Resolved(exe)))
	}
	bin, _ := paths.Getenv("BIN")
	if bin != "" && isKeptBuild(bin, home) {
		bin = "" // a joined Mac's sessions carry its kept build here, but what they run by name is the installed hl: the first on PATH
	}
	if bin == "" {
		for _, c := range paths.Commands {
			if p, err := exec.LookPath(c); err == nil {
				bin = p
				break
			}
		}
	}
	if bin != "" {
		installed = filepath.Dir(filepath.Dir(paths.Resolved(bin)))
	}
	return here, installed
}

// isKeptBuild is whether exe is the hl of the build a runner of this home took from its master (<home>/build/hl): the daemon's own
// binary, which launches agents by name, not a checkout run by hand. It lives in the home itself, so no checkout is installed beside it.
func isKeptBuild(exe, home string) bool {
	return paths.Resolved(exe) == filepath.Join(paths.Resolved(home), "build", "hl") // runner.BuildDir, which this package cannot import
}
