package team

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/handline/handline/go/agentctl/agent"
)

// Found is an agent CLI on this Mac and the login outside Handline it has or would have: the vendor, its folder as ~/<name>, whether
// its command is on the PATH, whether the vendor's own check says it is logged in (nil: it cannot be told; false with no folder) and
// whether Adopt takes it.
type Found struct {
	Vendor    string
	Source    string
	Installed bool
	LoggedIn  *bool
	Adoptable bool
}

// discoverable is the vendors whose own folder in the person's home Discover looks in, and that folder; claude first.
var discoverable = []struct{ vendor, dir string }{{"claude", ".claude"}, {"codex", ".codex"}}

// lookPath is exec.LookPath, a variable so a test can say which commands are installed.
var lookPath = exec.LookPath

// Discover is a row for each discoverable vendor whose command is installed or whose folder exists, the logged-in ones first, told
// from the vendor's credential check only, never a credential's content. A vendor with no driver here yet is found with its login
// unknown and not adoptable.
func Discover() []Found {
	out := []Found{}
	for _, d := range discoverable {
		f := Found{Vendor: d.vendor, Source: "~/" + d.dir, Installed: installed(d.vendor)}
		a, driven := agent.Lookup(d.vendor)
		if driven {
			_, f.Adoptable = a.(agent.Sharable)
		}
		if st, err := os.Stat(filepath.Join(agent.UserHome(), d.dir)); err != nil || !st.IsDir() {
			if !f.Installed {
				continue
			}
			if err == nil || errors.Is(err, fs.ErrNotExist) { // a folder that cannot be looked at says nothing of its login
				f.LoggedIn = new(false)
			}
		} else if driven {
			if in, known := a.CredentialPresent(filepath.Join(agent.UserHome(), d.dir)); known {
				f.LoggedIn = &in
			}
		}
		out = append(out, f)
	}
	slices.SortStableFunc(out, func(a, b Found) int { return cmp.Compare(rank(a), rank(b)) })
	return out
}

// rank orders Discover's rows: logged in first.
func rank(f Found) int {
	if f.LoggedIn != nil && *f.LoggedIn {
		return 0
	}
	return 1
}

// installed is whether the vendor's command (its agent.Tool's, else its name) is on the PATH.
func installed(vendor string) bool {
	command := vendor
	for _, t := range agent.Tools() {
		if t.Vendor == vendor {
			command = t.Command
		}
	}
	_, err := lookPath(command)
	return err == nil
}

// ErrNotAdoptable, ErrNoSource and ErrSourceLoggedOut are AdoptLink's refusals: a vendor whose login cannot be shared, a source
// Discover did not answer for it, and one it found logged out.
var (
	ErrNotAdoptable    = errors.New("cannot be shared with an account: add the account and log it in")
	ErrNoSource        = errors.New("no such login")
	ErrSourceLoggedOut = errors.New("that login is not logged in")
)

// Link is a file an account's config dir links to outside Handline: Name in the config dir, pointing at Target.
type Link struct{ Name, Target string }

// AdoptLink is the one link an account needs to use the vendor login Discover found at source (account.adopt): only its credential
// file, so the account's hooks, instructions and sessions stay out of the person's folder.
func AdoptLink(vendor, source string) (Link, error) {
	drv, registered := agent.Lookup(vendor)
	share, sharable := drv.(agent.Sharable)
	if !slices.ContainsFunc(discoverable, func(d struct{ vendor, dir string }) bool { return d.vendor == vendor }) || registered && !sharable {
		return Link{}, fmt.Errorf("a %q login %w", vendor, ErrNotAdoptable)
	}
	found := Discover()
	i := slices.IndexFunc(found, func(f Found) bool { return f.Vendor == vendor && f.Source == source })
	if i < 0 {
		return Link{}, fmt.Errorf("%w: %s", ErrNoSource, source)
	}
	if in := found[i].LoggedIn; in == nil || !*in || !sharable { // a vendor with no driver yet cannot tell its login
		return Link{}, fmt.Errorf("%w: %s", ErrSourceLoggedOut, source)
	}
	file := share.CredentialFile()
	return Link{Name: file, Target: filepath.Join(agent.UserHome(), strings.TrimPrefix(source, "~/"), file)}, nil
}
