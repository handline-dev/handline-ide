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

	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/protocol/rpc"
)

// BuildAutoKey is whether a lent machine on another Handline build than the master, of the master's OS and architecture, takes the
// master's own build and starts again on it (Auto, true, the default); Manual (false) waits for its row's Update (device.update).
const BuildAutoKey = "node_build_auto"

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
// master's build already or on another platform, or neither its Update nor a cluster update the master got through (which takes
// every machine, another person's too) asked it and Auto is off or it is not the owner's.
func (r *Registry) offer(node string, beat runner.Beat) *runner.BuildOffer {
	if r.Build == nil || r.Version == "" || beat.Version == r.Version || beat.Platform != r.Build.Platform {
		return nil
	}
	r.mu.Lock()
	asked := r.updates[node]
	r.mu.Unlock()
	if !asked && !r.updatingOn(Release(r.Version)) { // Auto: only for the owner's machines; another person's takes it at its own person's Update
		if owner, err := r.ownerNode(node); err != nil || !owner || r.BuildAuto == nil || !r.BuildAuto() {
			return nil
		}
	}
	files, err := r.Build.Files()
	if err != nil {
		if r.Log != nil {
			r.Log("nodes: the master's build is not offered: %v", err)
		}
		return nil
	}
	return &runner.BuildOffer{Version: r.Version, Files: files}
}

// appUpdate is the app_update a heartbeat's answer names to node, nil for none (no Mac app that reads updates there, or a master that
// runs no release): the master's release, which its app installs when it runs an older one, at once once its row's Update or a
// cluster update on that release asked for it, or on Auto (the owner's Mac with node_build_auto on) once no window is open there; the
// version the master's own Update installs; and the cluster update's version while one is under way. An app ahead of the master stays:
// the master goes up to it instead. handed is whether an Update's ask is answered: the app is told to install now, or runs the release.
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
	if r.AppNewer != nil {
		u.Newer = r.AppNewer()
	}
	if r.Updating != nil {
		u.Updating = r.Updating()
	}
	switch {
	case !Newer(rel, b.App.Version):
		return u, asked
	case asked || r.updatingOn(rel):
		u.Install = "now"
		return u, true
	}
	if owner, err := r.ownerNode(node); err == nil && owner && r.BuildAuto != nil && r.BuildAuto() {
		u.Install = "idle"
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

// AskUpdate has node's next heartbeat answer name the master's build, as Auto would (the Manual row's Update), and have its Mac app
// install the master's release; refused when node can take neither.
func (r *Registry) AskUpdate(node string) error {
	_, err := r.ask(node, false)
	return err
}

// DefaultUpdateWait is how long an Update waits for its hand-over: a runner beats every 15 s after an answer (runner.BeatEvery).
const DefaultUpdateWait = 45 * time.Second

// UpdateNode is a row's Update with its final result: it asks as AskUpdate does and returns once a heartbeat answer to node handed the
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

// UpdateTo is the version an Update installs on a runner last heard as b: the master's build when it can take it, else the master's
// release when its Mac app runs an older one; "" for none.
func (r *Registry) UpdateTo(b runner.Beat) string {
	if b.Version != r.Version && r.buildRefused(b) == "" {
		return r.Version
	}
	return r.appBehind(b)
}

// CannotTake is why a runner last heard as b stays off the master's build whatever it is asked: it refused the build, or it is on
// another platform with no Mac app to bring it. "" when it runs the build or can still get to it.
func (r *Registry) CannotTake(b runner.Beat) string {
	switch {
	case b.Version == r.Version || r.appBehind(b) != "":
		return ""
	case b.BuildRefused != "":
		return "it refused the master's build: " + b.BuildRefused
	case b.App != nil && b.App.Channel != "":
		return ""
	}
	return r.buildRefused(b)
}

// buildRefused is why node, last heard as b, cannot take the master's build, "" when it can.
func (r *Registry) buildRefused(b runner.Beat) string {
	switch {
	case r.Build == nil:
		return "this master serves no build of its own"
	case b.Version == r.Version:
		return "it runs the master's build already"
	case b.Platform != r.Build.Platform:
		return fmt.Sprintf("it is %s, not the master's %s: install Handline there", orUnknown(b.Platform), r.Build.Platform)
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
		return nil, rpc.Refused("this master serves no build of its own", "build", "")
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

// updatingOn is whether a cluster update is under way that the master on release rel has got through: it runs its version or a newer.
func (r *Registry) updatingOn(rel string) bool {
	if rel == "" || r.Updating == nil {
		return false
	}
	to := r.Updating()
	return to != "" && !Newer(to, rel)
}
