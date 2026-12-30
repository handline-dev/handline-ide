package nodes

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// BuildChunk bounds the data one node.build.read answer carries, as CopyChunk does a copy's.
const BuildChunk = CopyChunk

// Build is the handlined and hl this master runs, as it serves them to its runners (node.build.read): each opened at the start, so a
// file rebuilt in its place by a rename later is not what is served under this version; summed when first offered.
type Build struct {
	Platform string // GOOS/GOARCH
	files    map[string]*os.File
	mu       sync.Mutex
	sums     []runner.BuildFile
}

// OpenBuild opens handlined at exe and the hl beside it.
func OpenBuild(exe string) (*Build, error) {
	b := &Build{Platform: runner.Platform(), files: map[string]*os.File{}}
	for _, name := range runner.BuildNames {
		path := exe
		if name != "handlined" {
			path = filepath.Join(filepath.Dir(exe), name)
		}
		f, err := os.Open(path)
		if err != nil {
			b.Close()
			return nil, err
		}
		b.files[name] = f
	}
	return b, nil
}

// Files are its files' names, sizes and sha256 sums, summed once.
func (b *Build) Files() ([]runner.BuildFile, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sums != nil {
		return b.sums, nil
	}
	var sums []runner.BuildFile
	for _, name := range runner.BuildNames {
		h := sha256.New()
		n, err := io.Copy(h, io.NewSectionReader(b.files[name], 0, 1<<62))
		if err != nil {
			return nil, fmt.Errorf("%s: %w", name, err)
		}
		sums = append(sums, runner.BuildFile{Name: name, Size: n, Sum: hex.EncodeToString(h.Sum(nil))})
	}
	b.sums = sums
	return sums, nil
}

// Close closes its files.
func (b *Build) Close() {
	for _, f := range b.files {
		f.Close()
	}
}

// offer is the build a heartbeat's answer names to node, nil when it starts on none now: the master serves none, the runner is on the
// master's build already or on another platform, or its Update did not ask it and it is not the owner's or its app installs the
// master's release itself. Another person's Mac follows the master by itself through its app (appUpdate).
func (r *Registry) offer(node string, beat runner.Beat) *runner.BuildOffer {
	if r.Build == nil || r.Version == "" || beat.Version == r.Version || beat.Platform != r.Build.Platform {
		return nil
	}
	r.mu.Lock()
	now := r.updates[node]
	r.mu.Unlock()
	if !now { // the owner's machines follow by themselves, once no turn runs there; another person's takes it at its own person's Update
		if r.appBehind(beat) != "" { // its app installs the release: one way to update, not two
			return nil
		}
		if owner, err := r.ownerNode(node); err != nil || !owner {
			return nil
		}
	}
	files, err := r.Build.Files()
	if err != nil {
		if r.Log != nil {
			r.Log("nodes: the main computer's build is not offered: %v", err)
		}
		return nil
	}
	return &runner.BuildOffer{Version: r.Version, Files: files, Now: now}
}

// appUpdate is the app_update a heartbeat's answer names to node, nil for none (no Mac app that reads updates there, or a master that
// runs no release): the master's release, which its app installs when it runs an older one: at once once its row's Update asked for
// it, else by itself once no agent turn runs there (the runner holds it back while one runs) and its app allows it. An app ahead of the
// master stays: the master goes up to it instead. handed is whether an Update's ask is answered: the app is told to install now, or runs the release.
func (r *Registry) appUpdate(node string, b runner.Beat) (u *runner.AppUpdate, handed bool) {
	rel := Release(r.Version)
	r.mu.Lock()
	asked := rel != "" && r.appAsks[node] == rel
	if !asked || b.App == nil || !Newer(rel, b.App.Version) {
		delete(r.appAsks, node) // asked of a master version since gone, an app closed since (it installs at another Update), or installed
	}
	r.mu.Unlock()
	if rel == "" || b.App == nil || b.App.Channel == "" {
		return nil, false
	}
	u = &runner.AppUpdate{Version: rel}
	switch {
	case !Newer(rel, b.App.Version):
		return u, asked
	case asked:
		u.Install = runner.InstallNow
		return u, true
	default:
		u.Install = runner.InstallIdle
	}
	return u, false
}

// appBehind is the master's release when the app of a runner last heard as b runs an older one, "" when it runs it or a newer one, or
// reads no updates.
func (r *Registry) appBehind(b runner.Beat) string {
	if rel := Release(r.Version); rel != "" && b.App != nil && b.App.Channel != "" && Newer(rel, b.App.Version) {
		return rel
	}
	return ""
}

// AppBehind is the release an Update of node has its Mac app install, "" for none.
func (r *Registry) AppBehind(node string) string {
	b, _, ok := r.Heard(node)
	if !ok {
		return ""
	}
	return r.appBehind(b)
}

// DefaultUpdateWait is how long an Update waits for its hand-over: a runner beats every 15 s after an answer (runner.BeatEvery).
const DefaultUpdateWait = 45 * time.Second

// UpdateNode is a row's Update with its final result: it has node's next heartbeat answer name the master's build, as Auto would, and
// its Mac app install the master's release (refused when node can take neither), and returns once a heartbeat answer to node handed the
// update over. With none in UpdateWait it is refused and, when no other Update of it waits, the ask dropped, so the machine does not
// update after the refusal.
func (r *Registry) UpdateNode(node string) error {
	handed, err := r.ask(node, true)
	if err != nil {
		return err
	}
	wait := r.UpdateWait
	if wait <= 0 {
		wait = DefaultUpdateWait
	}
	select {
	case <-handed:
		return nil
	case <-time.After(wait):
	}
	r.updMu.Lock()
	defer r.updMu.Unlock()
	r.mu.Lock()
	defer r.mu.Unlock()
	select {
	case <-handed: // handed over just now
		return nil
	default:
	}
	r.handed[node] = slices.DeleteFunc(r.handed[node], func(c chan struct{}) bool { return c == handed })
	if len(r.handed[node]) == 0 { // no other Update of it waits for the ask
		delete(r.handed, node)
		delete(r.updates, node)
		delete(r.appAsks, node)
	}
	return rpc.Refused(fmt.Sprintf("no heartbeat from it took the update in %s", wait), "build", "")
}

// ask records node's Update; with wait, it returns a channel closed when a heartbeat answer hands it over.
func (r *Registry) ask(node string, wait bool) (chan struct{}, error) {
	b, _, ok := r.Heard(node)
	if !ok || !r.State(node).Up {
		return nil, rpc.Refused("it is offline", "build", "")
	}
	build := r.buildRefused(b)
	app := r.appBehind(b)
	if build != "" && app == "" {
		return nil, rpc.Refused(build, "build", "")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if build == "" {
		r.updates[node] = true
	}
	if app != "" {
		r.appAsks[node] = app
	}
	if !wait {
		return nil, nil
	}
	c := make(chan struct{})
	r.handed[node] = append(r.handed[node], c)
	return c, nil
}

// handOver ends the Updates of node waiting for a heartbeat answer: this one names what they asked.
func (r *Registry) handOver(node string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.handed[node] {
		close(c)
	}
	delete(r.handed, node)
}

// pressPrefix heads the meta rows of the presses a person's other machines have not been handed yet, one a node: the master's version
// at a press on the master's own machine, which they follow once it runs another, "" for a press elsewhere.
const pressPrefix = "update_press:"

// CarryPress has the other machines of pressed's person update as at a press of their own, once each is heard: a person's one press
// reaches all their machines. The master's own is not among them: it is pressed itself. It returns the machines the press waits for.
func (r *Registry) CarryPress(pressed string) (carried []string, err error) {
	from := ""
	if pressed == r.Self {
		from = r.Version
	}
	r.updMu.Lock() // a heartbeat hands an older press over whole before this one is kept
	defer r.updMu.Unlock()
	nodes, err := db.NodeIDs(r.DB)
	if err != nil {
		return carried, err
	}
	for _, n := range nodes {
		if n == pressed || n == r.Self {
			continue
		}
		if same, err := db.SameNodePerson(r.DB, n, pressed); err != nil {
			return carried, err
		} else if !same {
			continue
		}
		if err := db.SetMeta(r.DB, pressPrefix+n, from); err != nil {
			return carried, err
		}
		carried = append(carried, n)
	}
	return carried, nil
}

// askPressed asks node, last heard as b, to update when a press waits for it and the master can give it, as at its own row's Update;
// whether it asked. A press of a node already level with the master ends. updMu is held.
func (r *Registry) askPressed(node string, b runner.Beat) bool {
	from, ok, err := db.Meta(r.DB, pressPrefix+node)
	if err != nil {
		r.log("nodes: %s: the press that waits for it not read: %v", node, err)
	}
	if !ok || from != "" && from == r.Version {
		return false
	}
	app := r.appBehind(b)
	if b.Version == r.Version && app == "" {
		r.pressHanded(node)
		return false
	}
	build := r.buildRefused(b) == ""
	r.mu.Lock()
	defer r.mu.Unlock()
	if build {
		r.updates[node] = true
	}
	if app != "" {
		r.appAsks[node] = app
	}
	return build || app != ""
}

// pressHanded ends the press that waits for node. updMu is held.
func (r *Registry) pressHanded(node string) {
	if err := db.ClearMeta(r.DB, pressPrefix+node); err != nil {
		r.log("nodes: %s: the press that waited for it not cleared: %v", node, err)
	}
}

// UpdateTo is the version an Update installs on a runner last heard as b: the master's build when it can take it, else the master's
// release when its Mac app runs an older one; "" for none.
func (r *Registry) UpdateTo(b runner.Beat) string {
	if b.Version != r.Version && r.buildRefused(b) == "" {
		return r.Version
	}
	return r.appBehind(b)
}

// buildRefused is why node, last heard as b, cannot take the master's build, "" when it can.
func (r *Registry) buildRefused(b runner.Beat) string {
	switch {
	case r.Build == nil:
		return "this main computer serves no build of its own"
	case b.Version == r.Version:
		return "it runs the main computer's build already"
	case b.Platform != r.Build.Platform:
		return fmt.Sprintf("it is %s, not the main computer's %s: install Handline there", orUnknown(b.Platform), r.Build.Platform)
	}
	return ""
}

func orUnknown(s string) string {
	if s == "" {
		return "an older Handline"
	}
	return s
}

// buildRead is node.build.read: up to BuildChunk bytes of one file of the master's build, from offset.
func (r *Registry) buildRead(c *rpc.Conn, p map[string]any) (any, error) {
	if r.NodeOf(c.Root()) == "" {
		return nil, rpc.Refused("node.build.read is a runner's own call, on its link", "node", "")
	}
	if r.Build == nil {
		return nil, rpc.Refused("this main computer serves no build of its own", "build", "")
	}
	name, _ := p["name"].(string)
	f := r.Build.files[name]
	if f == nil {
		return nil, rpc.BadRequestError("name is handlined or hl", "name", rpc.InvalidParams)
	}
	off, ok := rpc.AsInt(p["offset"])
	if !ok || off < 0 {
		return nil, rpc.BadRequestError("offset is a whole number of bytes", "offset", rpc.InvalidParams)
	}
	buf := make([]byte, BuildChunk)
	n, err := f.ReadAt(buf, off)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return map[string]any{"data": buf[:n]}, nil
}
