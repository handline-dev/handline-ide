package screen

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/computeruse"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
)

const listed = `{"access": true, "windows": [{"id": 7, "app": "Finder", "bundle": "com.apple.finder", "pid": 100, "title": "Downloads"}, {"id": 9, "app": "Notes", "bundle": "com.apple.Notes", "pid": 200, "title": "x"}]}`

// signed is each process's code signature for codesign: its bundle id and signer ("apple", a team id, or "" for ad hoc).
var signed = map[string][2]string{"100": {"com.apple.finder", "apple"}, "200": {"com.apple.Notes", "apple"},
	"300": {"com.apple.finder", ""}, "400": {"com.example.tool", "ABCDE12345"}, "500": {"com.example.tool", "ZZZZZ99999"}, "600": {"com.apple.dt.Xcode", "appstore"}}

// codesign answers as codesign does for the processes in signed: --verify passes only the requirement their signature satisfies, and
// -d -r- prints their designated requirement.
func codesign(args []string) ([]byte, error) {
	sig, ok := signed[args[len(args)-1]]
	if !ok || sig[1] == "" {
		return []byte("code object is not signed at all"), errors.New("exit status 1")
	}
	if args[0] == "-d" {
		return []byte("designated => " + requirement(sig[0], sig[1])), nil
	}
	if args[1] != "-R="+requirement(sig[0], sig[1]) {
		return []byte("test-requirement: code failed to satisfy specified code requirement(s)"), errors.New("exit status 3")
	}
	return nil, nil
}

// TestMain blanks HANDLINE_AGENT, as the always list is written only by a person's process (protected.Put).
func TestMain(m *testing.M) {
	storetest.Main(m, []string{"HANDLINE_AGENT"}, nil)
}

// allowing answers every capture ask with d, and counts them.
func allowing(e *Env, d Answer) *[]Ask {
	var asks []Ask
	e.Ask = func(_ context.Context, _, _ string, c Ask) (Answer, bool, error) {
		asks = append(asks, c)
		return d, true, nil
	}
	return &asks
}

// granted and notGranted are whether macOS grants the helper screen recording, for env.
const granted, notGranted = true, false

// fakeHelper is the helper: the windows it lists, front first, and the picture it takes of one. Its calls are kept in ran.
type fakeHelper struct {
	windows []Window
	access  bool // Screen Recording
	err     error
	ran     *[]string
	picture func(scale any) []byte
	// acted is the params of each act the helper was asked to do, with the method.
	acted *[]map[string]any
	// tree is the tree text the helper reads now; an act changes it to treeAfter.
	tree, treeAfter string
	noop            bool
	// frame is the box an act answers for its element.
	frame map[string]any
	// streams gets the writing end of each window stream opened; nil opens none.
	streams chan *io.PipeWriter
}

func (f *fakeHelper) Stream(string, map[string]any) (io.ReadCloser, error) {
	if f.streams == nil {
		return nil, errors.New("no streams here")
	}
	r, w := io.Pipe()
	f.streams <- w
	return r, nil
}

func (f *fakeHelper) Call(method string, params map[string]any) (json.RawMessage, error) {
	*f.ran = append(*f.ran, fmt.Sprint(method, " ", params["windowId"]))
	if f.err != nil {
		return nil, f.err
	}
	var pids []int64
	for _, w := range f.windows {
		if !slices.Contains(pids, w.PID) {
			pids = append(pids, w.PID)
		}
	}
	reply := map[string]any{}
	switch method {
	case "listApps":
		var apps []map[string]any
		for _, pid := range pids {
			for _, w := range f.windows {
				if w.PID == pid {
					apps = append(apps, map[string]any{"name": w.App, "bundleId": w.Bundle, "pid": pid})
					break
				}
			}
		}
		reply["apps"] = apps
	case "listWindows":
		var ws []map[string]any
		for _, w := range f.windows {
			if params["app"] == appOf(w.PID) {
				ws = append(ws, map[string]any{"id": w.ID, "title": w.Title, "isMinimized": false, "isOffscreen": false})
			}
		}
		reply["windows"] = ws
	case "click", "typeText", "pressKey", "hotkey", "scroll":
		if f.acted != nil {
			*f.acted = append(*f.acted, map[string]any{"method": method, "params": params})
		}
		f.tree = f.treeAfter
		verification := map[string]any{"state": "verified"}
		if f.noop {
			verification = map[string]any{"state": "unverified", "reason": "suspected_noop"}
		}
		reply["action"] = map[string]any{"delivery": "background", "verification": verification}
		if f.frame != nil {
			reply["action"].(map[string]any)["elementFrame"] = f.frame
		}
		fallthrough
	case "getAppState":
		reply["snapshot"] = map[string]any{"window": map[string]any{"id": 7, "x": 10, "y": 20, "width": 400, "height": 300}, "treeText": f.tree, "elementCount": 3}
		if !f.access {
			reply["screenshot"], reply["screenshotStatus"] = nil, map[string]any{"state": "failed", "message": "Screen Recording permission is required for Handline Computer Use; grant permission."}
			break
		}
		pic := []byte("png")
		if f.picture != nil {
			pic = f.picture(params["screenshotScale"])
		}
		reply["screenshot"] = map[string]any{"data": base64.StdEncoding.EncodeToString(pic), "format": "png", "scale": 2}
		reply["screenshotStatus"] = map[string]any{"state": "captured"}
	}
	return json.Marshal(reply)
}

// windowsOf reads a window list as listed writes it.
func windowsOf(list string) []Window {
	var got struct{ Windows []Window }
	if err := json.Unmarshal([]byte(list), &got); err != nil {
		panic(err)
	}
	return got.Windows
}

func env(t *testing.T, access bool) (*Env, *[]string) {
	t.Helper()
	home := t.TempDir()
	db, err := store.Open(filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ran := &[]string{}
	e := &Env{DB: db, Home: home, Now: func() time.Time { return time.Unix(1700000000, 0) },
		Helper: &fakeHelper{windows: windowsOf(listed), access: access, ran: ran},
		Run: func(name string, args ...string) ([]byte, error) {
			if name == "codesign" {
				return codesign(args)
			}
			return nil, nil
		}}
	allowing(e, Answer{Allow: true})
	return e, ran
}

func events(t *testing.T, db *sql.DB) []string {
	var all string
	if err := db.QueryRow(`SELECT COALESCE(group_concat(agent || ' ' || payload, char(10)), '') FROM events WHERE kind = ?`, Event).Scan(&all); err != nil {
		t.Fatal(err)
	}
	if all == "" {
		return nil
	}
	return strings.Split(all, "\n")
}

func shot(e *Env, p map[string]any) (any, error) {
	q := map[string]any{"why": "look", "ask": "k"}
	for k, v := range p {
		q[k] = v
	}
	return e.shot(&rpc.Conn{}, q)
}

func TestShotSavesTheWindowAndLeavesOneEvent(t *testing.T) {
	e, ran := env(t, granted)
	var captured []string
	e.Captured = func(agent, app, title string) { captured = append(captured, agent, app, title) }
	got, err := shot(e, map[string]any{"agent": "a1", "app": "finder"})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"a1", "Finder", got.(map[string]any)["title"].(string)}; !slices.Equal(captured, want) {
		t.Errorf("captured %v, want %v", captured, want)
	}
	path := got.(map[string]any)["path"].(string)
	if !strings.HasPrefix(path, filepath.Join(e.Home, "shots", "a1")) || !strings.HasSuffix(path, "Finder.png") {
		t.Fatalf("path %s", path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(*ran, "|"), "getAppState 7") {
		t.Fatalf("ran %v", *ran)
	}
	ev := events(t, e.DB)
	if len(ev) != 1 || !strings.Contains(ev[0], `"app": "Finder"`) || !strings.Contains(ev[0], `"ok": true`) || !strings.Contains(ev[0], path) {
		t.Fatalf("events %v", ev)
	}
}

// An agent name that is a path is refused before anyone is asked or anything is captured: nothing is made outside the shots folder.
func TestAnAgentNameThatIsAPathMakesNoFolderOutsideTheShotsFolder(t *testing.T) {
	for _, name := range []string{"../../x", "..", ".", "a/b", `a\b`, "/tmp/x"} {
		e, ran := env(t, granted)
		asks := allowing(e, Answer{Allow: true})
		calls := map[string]func() (any, error){
			"shot": func() (any, error) { return shot(e, map[string]any{"agent": name, "app": "Finder"}) },
			"see": func() (any, error) {
				return e.see(&rpc.Conn{}, map[string]any{"agent": name, "app": "Finder", "why": "look", "ask": "k"})
			},
			"control": func() (any, error) {
				return e.control(&rpc.Conn{}, map[string]any{"agent": name, "app": "Finder", "why": "try", "ask": "k", "action": "click", "x": json.Number("1"), "y": json.Number("1")})
			},
			"list": func() (any, error) { return e.list(&rpc.Conn{}, map[string]any{"agent": name}) },
		}
		for method, call := range calls {
			var re *rpc.Error
			if _, err := call(); !errors.As(err, &re) || re.Code != "bad_request" {
				t.Errorf("%s as %q: %v, want bad_request", method, name, err)
			}
		}
		if len(*ran) != 0 || len(*asks) != 0 {
			t.Errorf("%q: the helper ran %v and %d asks were raised", name, *ran, len(*asks))
		}
		left, err := os.ReadDir(e.Home)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range left {
			if !strings.HasPrefix(f.Name(), "db.sqlite") {
				t.Errorf("%q left %s in the home", name, f.Name())
			}
		}
		if _, err := os.Stat(filepath.Join(filepath.Dir(e.Home), "x")); err == nil {
			t.Errorf("%q made a folder beside the home", name)
		}
	}
}

func TestDeniedSaysWhereToAllowIt(t *testing.T) {
	e, _ := env(t, notGranted)
	e.Captured = func(string, string, string) { t.Error("a denied capture names no window") }
	_, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"})
	if err == nil || !strings.Contains(err.Error(), Denied) {
		t.Fatalf("err %v", err)
	}
	if ev := events(t, e.DB); len(ev) != 1 || !strings.Contains(ev[0], `"ok": false`) {
		t.Fatalf("events %v", ev)
	}
}

func TestDeniedListSaysWhereToAllowItAndThatAnUpdateDropsTheGrant(t *testing.T) {
	e, _ := env(t, notGranted)
	e.Helper.(*fakeHelper).err = &computeruse.Error{Code: "permission_denied", Message: "Accessibility is not granted"}
	_, err := e.list(&rpc.Conn{}, map[string]any{"agent": "a1"})
	if err == nil || !strings.Contains(err.Error(), "turn Handline Computer Use on") || !strings.Contains(err.Error(), "add it again") {
		t.Fatalf("err %v", err)
	}
}

func TestAFailedWindowListReachesTheAgentInWords(t *testing.T) {
	e, _ := env(t, granted)
	e.Helper.(*fakeHelper).err = &computeruse.Error{Code: "failed", Message: "the helper could not list the windows"}
	for _, call := range []func() (any, error){
		func() (any, error) { return e.list(&rpc.Conn{}, map[string]any{"agent": "a1"}) },
		func() (any, error) { return shot(e, map[string]any{"agent": "a1", "app": "Finder"}) },
	} {
		_, err := call()
		var re *rpc.Error
		if !errors.As(err, &re) || re.Code == "internal" || re.Message != "the helper could not list the windows" {
			t.Fatalf("err %#v", err)
		}
	}
	if ev := events(t, e.DB); len(ev) != 1 || !strings.Contains(ev[0], "the helper could not list the windows") {
		t.Fatalf("events %v", ev)
	}
}

func TestHistoryListsCapturesNewestFirstAndPictureReadsOnlyTheirFile(t *testing.T) {
	e, _ := env(t, granted)
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Nope"}); err == nil {
		t.Fatal("no window should fail")
	}
	got, err := e.history(&rpc.Conn{}, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	cs := got.(map[string]any)["captures"].([]capture)
	if len(cs) != 2 || cs[0].Status != "failed" || cs[0].HasPicture || cs[1].Status != "ok" || !cs[1].HasPicture || cs[1].App != "Finder" || cs[1].Agent != "a1" {
		t.Fatalf("captures %+v", cs)
	}
	pic, err := e.picture(&rpc.Conn{}, map[string]any{"id": json.Number(fmt.Sprint(cs[1].ID))})
	if err != nil || pic.(map[string]any)["data"] != "cG5n" {
		t.Fatalf("picture %v %v", pic, err)
	}
	if _, err := e.picture(&rpc.Conn{}, map[string]any{"id": json.Number(fmt.Sprint(cs[0].ID))}); err == nil {
		t.Fatal("a failed capture has no picture")
	}
	outside := filepath.Join(t.TempDir(), "x.png")
	os.WriteFile(outside, []byte("secret"), 0o644)
	if _, err := e.DB.Exec(`UPDATE events SET payload = replace(payload, ?, ?) WHERE id = ?`, cs[1].Title, "", cs[1].ID); err != nil {
		t.Fatal(err)
	}
	var s string
	e.DB.QueryRow(`SELECT payload FROM events WHERE id = ?`, cs[1].ID).Scan(&s)
	var v map[string]any
	json.Unmarshal([]byte(s), &v)
	v["path"] = outside
	b, _ := json.Marshal(v)
	e.DB.Exec(`UPDATE events SET payload = ? WHERE id = ?`, string(b), cs[1].ID)
	if _, err := e.picture(&rpc.Conn{}, map[string]any{"id": json.Number(fmt.Sprint(cs[1].ID))}); err == nil {
		t.Fatal("a path outside the shots folder must not be read")
	}
}

func TestAShotIsAtPointsUnlessFull(t *testing.T) {
	pic := retina(t)
	e, _ := env(t, granted)
	e.Helper.(*fakeHelper).picture = func(scale any) []byte { // the helper's own scaling stands in: one pixel per point when asked
		if scale == nil {
			return pic
		}
		var b bytes.Buffer
		_ = png.Encode(&b, image.NewGray(image.Rect(0, 0, 20, 10)))
		return b.Bytes()
	}
	for _, c := range []struct {
		full bool
		w, h int
	}{{false, 20, 10}, {true, 40, 20}} {
		got, err := shot(e, map[string]any{"agent": "a1", "app": "Finder", "full": c.full})
		if err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(got.(map[string]any)["path"].(string))
		if err != nil {
			t.Fatal(err)
		}
		cfg, err := png.DecodeConfig(f)
		f.Close()
		if err != nil || cfg.Width != c.w || cfg.Height != c.h {
			t.Errorf("full %v: %dx%d, %v; want %dx%d", c.full, cfg.Width, cfg.Height, err, c.w, c.h)
		}
	}
}

func captures(ran []string) int {
	n := 0
	for _, r := range ran {
		if strings.HasPrefix(r, "getAppState") {
			n++
		}
	}
	return n
}

// An app not always allowed is asked of a person with the app and why: Don't allow is the command's error with their note, kept as a
// refused capture, and nothing is captured; Allow once captures and asks again next time.
func TestACaptureAsksAndADenyIsTheErrorWithTheNote(t *testing.T) {
	e, ran := env(t, granted)
	asks := allowing(e, Answer{Note: "private"})
	_, err := shot(e, map[string]any{"agent": "a1", "app": "Finder", "why": " check the download "})
	var re *rpc.Error
	if !errors.As(err, &re) || re.Message != "the capture of Finder was not allowed: private" || captures(*ran) != 0 {
		t.Fatalf("err %v, ran %v", err, *ran)
	}
	if len(*asks) != 1 || (*asks)[0].Bundle != "com.apple.finder" || (*asks)[0].Name != "Finder" || (*asks)[0].Why != "check the download" || (*asks)[0].Keep == nil {
		t.Fatalf("asks %+v", *asks)
	}
	if ev := events(t, e.DB); len(ev) != 1 || !strings.Contains(ev[0], `"status": "refused"`) || !strings.Contains(ev[0], "private") ||
		strings.Contains(ev[0], "Downloads") {
		t.Fatalf("events %v", ev)
	}
	asks = allowing(e, Answer{Allow: true})
	for range 2 {
		if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err != nil {
			t.Fatal(err)
		}
	}
	if len(*asks) != 2 || captures(*ran) != 2 {
		t.Fatalf("asks %d, captures %d", len(*asks), captures(*ran))
	}
	e.Ask = func(context.Context, string, string, Ask) (Answer, bool, error) { return Answer{}, false, nil }
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err == nil || !strings.Contains(err.Error(), "nobody answered") {
		t.Fatalf("unanswered: %v", err)
	}
}

// Always allow keeps the app for every agent: another agent's capture asks nothing, and the list gives that app's titles only. Taken
// off, the next capture asks again.
func TestAlwaysAllowIsForEveryAgentUntilTakenOff(t *testing.T) {
	e, ran := env(t, granted)
	asks := allowing(e, Answer{Allow: true})
	keep := func(_ context.Context, _, _ string, c Ask) (Answer, bool, error) {
		*asks = append(*asks, c)
		return Answer{Allow: true}, true, c.Keep()
	}
	e.Ask = keep
	var emitted []string
	e.Emit = func(topic, typ string, _ map[string]any) error { emitted = append(emitted, topic+" "+typ); return nil }
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err != nil {
		t.Fatal(err)
	}
	if _, err := shot(e, map[string]any{"agent": "a2", "window": json.Number("7")}); err != nil {
		t.Fatal(err)
	}
	if len(*asks) != 1 || captures(*ran) != 2 || !slices.Equal(emitted, []string{"agents screen.always_changed"}) {
		t.Fatalf("asks %d, captures %d, emitted %v", len(*asks), captures(*ran), emitted)
	}
	got, err := e.always(&rpc.Conn{}, nil)
	if apps := got.(map[string]any)["apps"].([]map[string]any); err != nil || len(apps) != 1 || apps[0]["bundle"] != "com.apple.finder" || apps[0]["name"] != "Finder" || apps[0]["kind"] != KindCapture {
		t.Fatalf("always %v %v", got, err)
	}
	l, err := e.list(&rpc.Conn{}, map[string]any{"agent": "a2"})
	if ws := l.(map[string]any)["windows"].([]Window); err != nil || ws[0].Title != "Downloads" || ws[1].Title != "" || ws[1].Bundle != "com.apple.Notes" {
		t.Fatalf("list %+v %v", l, err)
	}
	if removed, err := disallow(e.Home, "com.apple.finder"); err != nil || !removed {
		t.Fatalf("removed %v %v", removed, err)
	}
	if _, err := shot(e, map[string]any{"agent": "a2", "app": "Finder"}); err != nil || len(*asks) != 2 {
		t.Fatalf("asked again: %v, asks %d", err, len(*asks))
	}
}

// The app asked for is the window's by its process's bundle id: a window whose app calls itself Finder is not the Finder that is
// always allowed, so its capture asks, naming its own bundle id.
func TestAWindowNamedAfterAnAllowedAppIsAskedByItsOwnBundle(t *testing.T) {
	e, _ := env(t, granted)
	if err := allowAlways(e.Home, AlwaysApp{Bundle: "com.apple.finder", Signer: "apple", Name: "Finder", Since: 1}); err != nil {
		t.Fatal(err)
	}
	windows(e, `{"access": true, "windows": [{"id": 3, "app": "Finder", "bundle": "dev.copycat.finder", "pid": 300, "title": "Mail"}, {"id": 7, "app": "Finder", "bundle": "com.apple.finder", "pid": 100, "title": "Downloads"}]}`)
	asks := allowing(e, Answer{Note: "no"})
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "Finder"}); err == nil || len(*asks) != 1 || (*asks)[0].Bundle != "dev.copycat.finder" {
		t.Fatalf("err %v, asks %+v", err, *asks)
	}
	l, _ := e.list(&rpc.Conn{}, map[string]any{"agent": "a1"})
	if ws := l.(map[string]any)["windows"].([]Window); ws[0].Title != "" || ws[1].Title != "Downloads" {
		t.Fatalf("list %+v", ws)
	}
	if _, err := shot(e, map[string]any{"agent": "a1", "app": "com.apple.finder"}); err != nil || len(*asks) != 1 {
		t.Fatalf("by bundle id: %v, asks %d", err, len(*asks))
	}
}

// windows makes e's window list list, its processes signed as in signed.
func windows(e *Env, list string) { e.Helper.(*fakeHelper).windows = windowsOf(list) }

// A process that names itself with an allowed app's bundle id but is not signed as that app is asked, its title hidden, and offered no
// Always allow, as it is signed ad hoc. One signed by another team than the kept one is asked too, and offered Always for its own.
func TestAnAllowedBundleIDOfAnotherSignerIsAsked(t *testing.T) {
	e, _ := env(t, granted)
	for _, a := range []AlwaysApp{{Bundle: "com.apple.finder", Signer: "apple", Name: "Finder"}, {Bundle: "com.example.tool", Signer: "ABCDE12345", Name: "Tool"}} {
		if err := allowAlways(e.Home, a); err != nil {
			t.Fatal(err)
		}
	}
	windows(e, `{"access": true, "windows": [{"id": 3, "app": "Finder", "bundle": "com.apple.finder", "pid": 300, "title": "Mail"}, `+
		`{"id": 8, "app": "Finder", "bundle": "com.apple.finder", "pid": 100, "title": "Downloads"}, {"id": 2, "app": "Finder", "bundle": "com.apple.finder", "pid": 300, "title": "Mail 2"}, `+
		`{"id": 4, "app": "Tool", "bundle": "com.example.tool", "pid": 400, "title": "mine"}, {"id": 5, "app": "Tool", "bundle": "com.example.tool", "pid": 500, "title": "theirs"}]}`)
	run, checks := e.Run, 0
	e.Run = func(name string, args ...string) ([]byte, error) {
		if name == "codesign" {
			checks++
		}
		return run(name, args...)
	}
	l, _ := e.list(&rpc.Conn{}, map[string]any{"agent": "a1"})
	ws := l.(map[string]any)["windows"].([]Window)
	titles := []string{}
	for _, w := range ws {
		titles = append(titles, w.Title)
		if w.PID != 0 {
			t.Fatalf("a pid given out: %+v", w)
		}
	}
	if !slices.Equal(titles, []string{"", "", "Downloads", "mine", ""}) || checks != 4 {
		t.Fatalf("titles %q, %d signature checks", titles, checks)
	}
	e.Run = run
	asks := allowing(e, Answer{Note: "no"})
	for _, win := range []string{"3", "4", "5"} {
		_, _ = shot(e, map[string]any{"agent": "a1", "window": json.Number(win)})
	}
	if len(*asks) != 2 || (*asks)[0].Keep != nil || (*asks)[1].Keep == nil {
		t.Fatalf("asks %+v", *asks)
	}
}

// Always allow keeps the signer of the process asked for: Apple's, the Mac App Store's, or the team's.
func TestAlwaysKeepsTheSigner(t *testing.T) {
	e, _ := env(t, granted)
	e.Ask = func(_ context.Context, _, _ string, c Ask) (Answer, bool, error) {
		return Answer{Allow: true}, true, c.Keep()
	}
	windows(e, `{"access": true, "windows": [{"id": 7, "app": "Finder", "bundle": "com.apple.finder", "pid": 100}, {"id": 5, "app": "Tool", "bundle": "com.example.tool", "pid": 500}, {"id": 6, "app": "Xcode", "bundle": "com.apple.dt.Xcode", "pid": 600}]}`)
	for _, win := range []string{"7", "5", "6"} {
		if _, err := shot(e, map[string]any{"agent": "a1", "window": json.Number(win)}); err != nil {
			t.Fatal(err)
		}
	}
	apps, _ := Always(e.Home)
	signers := []string{}
	for _, a := range apps {
		signers = append(signers, a.Signer)
	}
	if slices.Sort(signers); !slices.Equal(signers, []string{"ZZZZZ99999", "apple", "appstore"}) {
		t.Fatalf("%+v", apps)
	}
}

// A capture without a reason is refused with the flag that gives one, before anything is listed or asked.
func TestACaptureWithNoReasonShowsTheFlag(t *testing.T) {
	e, ran := env(t, granted)
	_, err := e.shot(&rpc.Conn{}, map[string]any{"agent": "a1", "app": "Finder", "ask": "k", "why": " "})
	if err == nil || !strings.Contains(err.Error(), `--why "<what for>"`) || len(*ran) != 0 {
		t.Fatalf("err %v, ran %v", err, *ran)
	}
}

// Only a person writes the always list: an agent's session is refused by the store itself.
func TestAnAgentCannotWriteTheAlwaysList(t *testing.T) {
	e, _ := env(t, granted)
	t.Setenv("HANDLINE_AGENT", "a1")
	if err := allowAlways(e.Home, AlwaysApp{Bundle: "com.apple.finder", Name: "Finder"}); err == nil {
		t.Fatal("an agent kept an app")
	}
	if apps, _ := Always(e.Home); len(apps) != 0 {
		t.Fatalf("apps %v", apps)
	}
}

// An app's icon comes from this Mac by bundle id; an app it does not have is not_found, and a bundle id that is not one is refused unasked.
func TestIconIsByBundleID(t *testing.T) {
	e, _ := env(t, granted)
	var args []string
	e.Run = func(name string, a ...string) ([]byte, error) {
		args = a
		if a[len(a)-1] == "com.apple.finder" {
			return []byte("aWNvbg==\n"), nil
		}
		return []byte("\n"), nil
	}
	got, err := e.icon(&rpc.Conn{}, map[string]any{"bundle": "com.apple.finder"})
	if err != nil || got.(map[string]any)["data"] != "aWNvbg==" || got.(map[string]any)["mime"] != "image/png" {
		t.Fatalf("%v %v", got, err)
	}
	if _, err := e.icon(&rpc.Conn{}, map[string]any{"bundle": "no.such.app"}); err == nil || !strings.Contains(err.Error(), "no app no.such.app") {
		t.Fatalf("missing: %v", err)
	}
	args = nil
	if _, err := e.icon(&rpc.Conn{}, map[string]any{"bundle": "-e x"}); err == nil || args != nil {
		t.Fatalf("bad bundle: %v, ran %v", err, args)
	}
}

// retina is a 40x20 picture, as the helper gives when not asked to scale to points.
func retina(t *testing.T) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewGray(image.Rect(0, 0, 40, 20))); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
