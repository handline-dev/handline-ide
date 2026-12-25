// Package agentstart starts the programs agents run through the helper app Handline Agent (tools/agent-start) on macOS, so macOS files
// them, and the permission windows they raise, under that name: what a person allowed the Handline app is not an agent's. Where no helper
// is installed (a checkout's run, Linux) a program starts as it is.
package agentstart

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sync"
)

// Bundle is the helper's folder name, beside the daemon in the app and in the home it is installed to.
const Bundle = "Handline Agent.app"

const exeInBundle = "Contents/MacOS/agent-start"

// inUse is the helper Wrap starts through: where it was installed from and to, and the hash of the carried one's program, which every
// start checks the installed one against, so a program put in its place (the home is every agent's to write) is not started as the
// helper. With none carried it is the hash of the one installed when Use ran.
var inUse struct {
	sync.Mutex
	carried, home, app string
	sum                [sha256.Size]byte
}

// Use installs the helper carried in dir (beside the daemon) into home, as Install does, and makes Wrap start programs through it. It is
// the helper's path, "" when none is carried or installed: then Wrap starts programs as they are.
func Use(dir, home string) (string, error) {
	inUse.Lock()
	defer inUse.Unlock()
	inUse.carried, inUse.home, inUse.app = dir, home, ""
	app, err := Install(dir, home)
	if app == "" || err != nil {
		return "", err
	}
	sum, err := hash(filepath.Join(dir, Bundle))
	if errors.Is(err, fs.ErrNotExist) {
		sum, err = hash(app)
	}
	if err != nil {
		return "", err
	}
	inUse.app, inUse.sum = app, sum
	return app, nil
}

// Stop makes Wrap start programs as they are.
func Stop() {
	inUse.Lock()
	defer inUse.Unlock()
	inUse.app = ""
}

// App is the helper app in use, "" for none.
func App() string {
	inUse.Lock()
	defer inUse.Unlock()
	return inUse.app
}

// Wrap is argv started through the helper when one is in use, else argv itself. A helper whose program is not the carried one's is
// copied again from the one carried first.
func Wrap(argv []string) []string {
	inUse.Lock()
	defer inUse.Unlock()
	if inUse.app == "" || len(argv) == 0 {
		return argv
	}
	if sum, err := hash(inUse.app); err != nil || sum != inUse.sum {
		if err := reinstall(); err != nil {
			return argv
		}
	}
	return append([]string{filepath.Join(inUse.app, exeInBundle)}, argv...)
}

func reinstall() error {
	from := filepath.Join(inUse.carried, Bundle)
	want, err := hash(from)
	if err != nil {
		return err
	}
	if err := copyIn(from, inUse.app); err != nil {
		return err
	}
	if have, err := hash(inUse.app); err != nil || have != want {
		return fmt.Errorf("%s is not the helper copied to it", inUse.app)
	}
	inUse.sum = want
	return nil
}

// Dir is the folder of home the helper is installed in.
func Dir(home string) string { return filepath.Join(home, "agent-start") }

// Install puts the helper app carried in dir at home's agent-start folder and is its path there. A copy already there is kept while its
// version and its program's bytes are the carried one's: the grants a person gave it hold for its exact bytes, and a program that
// differs may be one an agent put there, which only the carried one tells from a rebuild. With none carried (a build the daemon took
// from another machine) the copy installed before is used; with neither, ("", nil).
func Install(dir, home string) (string, error) {
	from := filepath.Join(dir, Bundle)
	to := filepath.Join(Dir(home), Bundle)
	want, err := version(from)
	if errors.Is(err, fs.ErrNotExist) {
		if _, err := os.Stat(filepath.Join(to, exeInBundle)); err == nil {
			return to, nil
		}
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if have, err := version(to); err == nil && have == want {
		carried, err := hash(from)
		if err != nil {
			return "", err
		}
		if kept, err := hash(to); err == nil && kept == carried {
			return to, nil
		}
	}
	return to, copyIn(from, to)
}

// copyIn makes to a copy of the bundle from, replacing what is there.
func copyIn(from, to string) error {
	tmp := to + ".new"
	if err := os.RemoveAll(tmp); err != nil {
		return err
	}
	if err := os.CopyFS(tmp, os.DirFS(from)); err != nil {
		return fmt.Errorf("copying %s: %w", from, err)
	}
	if err := os.RemoveAll(to); err != nil {
		return fmt.Errorf("replacing %s: %w", to, err)
	}
	if err := os.Rename(tmp, to); err != nil {
		return fmt.Errorf("replacing %s: %w", to, err)
	}
	return nil
}

func hash(app string) ([sha256.Size]byte, error) {
	b, err := os.ReadFile(filepath.Join(app, exeInBundle))
	if err != nil {
		return [sha256.Size]byte{}, err
	}
	return sha256.Sum256(b), nil
}

var versionRE = regexp.MustCompile(`<key>CFBundleVersion</key>\s*<string>([^<]+)</string>`)

func version(app string) (string, error) {
	b, err := os.ReadFile(filepath.Join(app, "Contents", "Info.plist"))
	if err != nil {
		return "", err
	}
	m := versionRE.FindSubmatch(b)
	if m == nil {
		return "", fmt.Errorf("%s names no version", app)
	}
	return string(bytes.TrimSpace(m[1])), nil
}
