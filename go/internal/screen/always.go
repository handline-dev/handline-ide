package screen

import (
	"cmp"
	"database/sql"
	"encoding/json"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/sysres"
)

// AlwaysApp is an app a person answered Always allow for: any agent captures its windows with no ask, and sees their titles in
// screen.list. Bundle is the app's bundle id and Signer who signed it, "apple" or a developer team id: a process is the app only when
// its code signature satisfies the two, as any app can name itself with another's bundle id. Name is how it showed then.
type AlwaysApp struct {
	// Kind is KindControl for an app agents may drive too; "" or KindCapture lets them capture only.
	Kind   string `json:"kind,omitempty"`
	Bundle string `json:"bundle"`
	Signer string `json:"signer"`
	Name   string `json:"name"`
	Since  int64  `json:"since"`
}

// alwaysNS and alwaysName are the protected store's entry of the list: only a person's process writes there, never an agent's.
const alwaysNS, alwaysName = "screen-capture", "always"

// alwaysMu orders a read and write of the list, so two answers at once both stay.
var alwaysMu sync.Mutex

// Always is the apps always allowed, newest first; none when the store cannot be read.
func Always(home string) ([]AlwaysApp, error) {
	v, ok := protected.New(home).Get(alwaysNS, alwaysName)
	if !ok || v == "" {
		return []AlwaysApp{}, nil
	}
	var apps []AlwaysApp
	return apps, json.Unmarshal([]byte(v), &apps)
}

func saveAlways(home string, apps []AlwaysApp) error {
	st := protected.New(home)
	if len(apps) == 0 {
		return st.Delete(alwaysNS, alwaysName)
	}
	slices.SortStableFunc(apps, func(a, b AlwaysApp) int { return cmp.Compare(b.Since, a.Since) })
	b, err := json.Marshal(apps)
	if err != nil {
		return err
	}
	return st.Put(alwaysNS, alwaysName, string(b))
}

// allowAlways keeps app on the list, once, by its bundle id.
func allowAlways(home string, app AlwaysApp) error {
	alwaysMu.Lock()
	defer alwaysMu.Unlock()
	apps, err := Always(home)
	if err != nil {
		return err
	}
	if old, kept := alwaysOf(apps, app.Bundle); kept && covers(old.Kind, app.Kind) && old.Signer == app.Signer {
		return nil // a capture answer never takes a control one down
	}
	apps = slices.DeleteFunc(apps, func(a AlwaysApp) bool { return a.Bundle == app.Bundle })
	return saveAlways(home, append(apps, app))
}

// disallow takes bundle off the list, and says whether it was on: its next capture is asked again.
func disallow(home, bundle string) (bool, error) {
	alwaysMu.Lock()
	defer alwaysMu.Unlock()
	apps, err := Always(home)
	if err != nil {
		return false, err
	}
	kept := slices.DeleteFunc(slices.Clone(apps), func(a AlwaysApp) bool { return a.Bundle == bundle })
	if len(kept) == len(apps) {
		return false, nil
	}
	return true, saveAlways(home, kept)
}

// alwaysOf is bundle's entry in apps. An app with no bundle id has none.
func alwaysOf(apps []AlwaysApp, bundle string) (AlwaysApp, bool) {
	i := slices.IndexFunc(apps, func(a AlwaysApp) bool { return a.Bundle == bundle })
	if bundle == "" || i < 0 {
		return AlwaysApp{}, false
	}
	return apps[i], true
}

// signerApple is an entry's signer for an app Apple signed into the system, signerAppStore for one Apple signed for the Mac App Store
// (its own Xcode and Keynote too), whose leaf certificate names no team of the developer's.
const signerApple, signerAppStore = "apple", "appstore"

var teamID = regexp.MustCompile(`^[A-Z0-9]{10}$`)

// requirement is the code requirement a process of bundle signed by signer satisfies, built from the two here: an app's own designated
// requirement is never trusted, as an agent can sign its code with any requirement it likes.
func requirement(bundle, signer string) string {
	switch signer {
	case signerApple:
		return `identifier "` + bundle + `" and anchor apple`
	case signerAppStore:
		return `identifier "` + bundle + `" and anchor apple generic and certificate leaf[field.1.2.840.113635.100.6.1.9] exists`
	}
	return `identifier "` + bundle + `" and anchor apple generic and certificate leaf[subject.OU] = "` + signer + `"`
}

// satisfies is whether the running process pid is bundle signed by signer, checked on the process, never on a bundle's path.
func (e *Env) satisfies(pid int64, bundle, signer string) bool {
	if pid <= 0 || !bundleID.MatchString(bundle) || (signer != signerApple && signer != signerAppStore && !teamID.MatchString(signer)) {
		return false
	}
	_, err := e.run("codesign", "--verify", "-R="+requirement(bundle, signer), strconv.FormatInt(pid, 10))
	return err == nil
}

// teamOfRequirement finds the team id a designated requirement names: only a candidate, which satisfies then checks.
var teamOfRequirement = regexp.MustCompile(`certificate leaf\[subject\.OU\] = "?([A-Z0-9]{10})"?`)

// signerOf is who signed the process pid as bundle: Apple, the Mac App Store, or a developer team with Apple's certificate. "" for code
// signed ad hoc, by itself, or not at all, which Always allow is not offered for. The check is of the process's signature, not of
// every library it loaded.
func (e *Env) signerOf(pid int64, bundle string) string {
	if pid <= 0 || !bundleID.MatchString(bundle) {
		return ""
	}
	for _, signer := range []string{signerApple, signerAppStore} {
		if e.satisfies(pid, bundle, signer) {
			return signer
		}
	}
	out, _ := e.run("codesign", "-d", "-r-", strconv.FormatInt(pid, 10))
	if m := teamOfRequirement.FindSubmatch(out); m != nil && e.satisfies(pid, bundle, string(m[1])) {
		return string(m[1])
	}
	return ""
}

func (a AlwaysApp) view() map[string]any {
	return map[string]any{"kind": cmp.Or(a.Kind, KindCapture), "bundle": a.Bundle, "name": a.Name, "since": time.Unix(a.Since, 0).UTC().Format(time.RFC3339)}
}

// iconScript writes an app's icon, by its bundle id (the first argument), as base64 PNG at 64 points; nothing for an app this Mac does
// not have.
const iconScript = `ObjC.import('AppKit');
function run(argv) {
var ws = $.NSWorkspace.sharedWorkspace, url = ws.URLForApplicationWithBundleIdentifier(argv[0]);
if (url.isNil()) return '';
var cg = ws.iconForFile(url.path).CGImageForProposedRectContextHints($.NSMakeRect(0, 0, 64, 64), $(), $());
return $.NSBitmapImageRep.alloc.initWithCGImage(cg).representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $()).base64EncodedStringWithOptions(0).js;
}`

var bundleID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]*$`)

func bundleParam(p map[string]any) (string, error) {
	b, _ := p["bundle"].(string)
	if !bundleID.MatchString(b) {
		return "", rpc.BadRequestError("bundle is an app's bundle id", "bundle", rpc.InvalidParams)
	}
	return b, nil
}

// icon is an app's icon as the daemon's Mac has it, by bundle id, so a person at another Mac or a phone sees it.
func (e *Env) icon(c *rpc.Conn, p map[string]any) (any, error) {
	bundle, err := bundleParam(p)
	if err != nil {
		return nil, err
	}
	out, err := e.run("osascript", "-l", "JavaScript", "-e", iconScript, bundle)
	data := strings.TrimSpace(string(out))
	if err != nil || data == "" {
		return nil, rpc.NotFoundError("no app " + bundle + " on " + sysres.OwnName(e.DB, e.Home))
	}
	return map[string]any{"mime": "image/png", "data": data}, nil
}

func (e *Env) always(c *rpc.Conn, p map[string]any) (any, error) {
	apps, err := Always(e.Home)
	if err != nil {
		return nil, err
	}
	out := make([]map[string]any, len(apps))
	for i, a := range apps {
		out[i] = a.view()
	}
	return map[string]any{"apps": out}, nil
}

// alwaysRemove takes an app off the always list, a person's write: its next capture is asked again.
func (e *Env) alwaysRemove(c *rpc.Conn, p map[string]any) (any, error) {
	bundle, err := bundleParam(p)
	if err != nil {
		return nil, err
	}
	removed := false
	out, err := c.Effect(func(*sql.Tx) (map[string]any, error) {
		removed, err = disallow(e.Home, bundle)
		return map[string]any{"accepted": true, "removed": removed}, err
	})
	if err == nil && removed {
		e.alwaysChanged()
	}
	return out, err
}
