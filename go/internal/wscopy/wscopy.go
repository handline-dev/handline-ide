// Package wscopy gives a workspace its own copy on a machine an open task of it is placed on (docs/several-machines.md section 7): each of
// its folders cloned from its remote there, recorded in workspace_copies. It is a level trigger: every pass looks at the open tasks'
// machines and clones what is missing, so a copy is made the same whether a task was placed a second ago or the daemon was down when it was.
// The workspace's own machine needs none, and a workspace with a folder that has no remote cannot be copied.
package wscopy

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/projectdir"
)

// Copier makes the copies.
type Copier struct {
	DB   db.Q
	Self string // the main computer's node id
	// Machine is node as projects are made there (nodes.Registry.Project), or why it cannot be reached now; the main computer's own is Local.
	Machine func(node string) (projectdir.Remote, error)
	Local   projectdir.Remote
	// Name is a machine's name as people read it.
	Name func(node string) string
	// Link is what stands for node's connection now (nil with none; its own value for each new connection). A failed copy is tried again when
	// the connection it failed on is replaced, the workspace's remotes change, or its retry wait expires.
	Link   func(node string) any
	Now    func() time.Time
	Log    func(format string, a ...any)
	Copied func(workspace int64, node string)

	mu    sync.Mutex
	tries map[want]*try
	asked map[want][]string // the agents a task's handoff waits on a copy for, by workspace and machine, though no task or pick places them there
}

type want = team.CopyWant

// try is what one copy has come to: the folders already cloned for it, the last failure, what the failure was made of (the remotes
// cloned from) and the connection it failed on.
type try struct {
	folders map[string]string
	err     string
	basis   string
	link    any
	running bool
	retryAt time.Time
	delay   time.Duration
}

// basisOf is what a copy of ws is cloned from, as one string that changes when a remote does.
func (c *Copier) basisOf(ws int64) string {
	origins, _ := c.originsOf(ws)
	keys := make([]string, 0, len(origins))
	for f := range origins {
		keys = append(keys, f)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, f := range keys {
		b.WriteString(f + "=" + origins[f] + "\n")
	}
	return b.String()
}

func (c *Copier) link(node string) any {
	if c.Link == nil {
		return nil
	}
	return c.Link(node)
}

func (c *Copier) now() time.Time {
	if c.Now != nil {
		return c.Now()
	}
	return time.Now()
}

func (c *Copier) log(format string, a ...any) {
	if c.Log != nil {
		c.Log(format, a...)
	}
}

// own is whether node is the machine workspace lives on.
func (c *Copier) own(site team.WorkspaceSite, node string) bool {
	return node == site.Machine || site.Machine == "" && node == c.Self
}

// Holds is whether node holds workspace ws: it is its own machine or has a copy.
func (c *Copier) Holds(ws int64, node string) bool {
	site, err := team.SiteOf(c.DB, ws)
	if err != nil {
		return false
	}
	if c.own(site, node) {
		return true
	}
	folders, ok, err := team.CopyFolders(c.DB, ws, node)
	if err != nil || !ok {
		return false
	}
	for _, f := range site.Folders {
		if folders[f] == "" {
			return false // a folder added since the copy was made
		}
	}
	return true
}

// originsOf is what each folder of ws is cloned from, by its cleaned path.
func (c *Copier) originsOf(ws int64) (map[string]string, error) {
	raw, err := team.OriginsOf(c.DB, ws)
	out := map[string]string{}
	for f, url := range raw {
		out[filepath.Clean(f)] = url
	}
	return out, err
}

// Copyable is why workspace ws cannot be copied to another machine, "" when it can: every folder of it is cloned from a remote.
func (c *Copier) Copyable(ws int64) string {
	site, err := team.SiteOf(c.DB, ws)
	if err != nil {
		return "its folders could not be read"
	}
	origins, err := c.originsOf(ws)
	if err != nil {
		return "its folders could not be read"
	}
	for _, f := range site.Folders {
		if origins[f] == "" {
			return site.Name + " has no remote to copy"
		}
	}
	return ""
}

// Wait is why node holds no copy of ws yet, said of the workspace and the machine by name: "" when it holds one. A machine that cannot be
// copied to says so, one being copied says that, and one whose copy failed says the failure.
func (c *Copier) Wait(ws int64, node string) string {
	if c.Holds(ws, node) {
		return ""
	}
	site, err := team.SiteOf(c.DB, ws)
	if err != nil {
		return "its workspace could not be read"
	}
	device := c.Name(node)
	if why := c.Copyable(ws); why != "" {
		return site.Name + " has no remote to copy to " + device
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if t := c.tries[want{Workspace: ws, Node: node}]; t != nil && t.err != "" && !t.running {
		return fmt.Sprintf("%s could not be copied to %s: %s", site.Name, device, t.err)
	}
	return "copying " + site.Name + " to " + device
}

// Ask has the workspace copied to node for agent, which a handed-off branch waits to reach there: no task of it is placed on node and no
// person picked it, which are what the sweep copies for. The agent is told when the copy is made (Askers).
func (c *Copier) Ask(workspace int64, node, agent string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.asked == nil {
		c.asked = map[want][]string{}
	}
	w := want{Workspace: workspace, Node: node}
	if !slices.Contains(c.asked[w], agent) {
		c.asked[w] = append(c.asked[w], agent)
	}
}

// Askers are the agents Ask kept for a copy that has been made, and forgets them.
func (c *Copier) Askers(workspace int64, node string) []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	w := want{Workspace: workspace, Node: node}
	agents := c.asked[w]
	delete(c.asked, w)
	return agents
}

// Sweep starts the copies the open tasks need and have not got, each in its own goroutine, and returns at once.
func (c *Copier) Sweep() error {
	wants, err := team.CopyWants(c.DB)
	if err != nil {
		return err
	}
	c.mu.Lock()
	for w := range c.asked {
		wants = append(wants, w)
	}
	c.mu.Unlock()
	for _, w := range wants {
		if c.Holds(w.Workspace, w.Node) || c.Copyable(w.Workspace) != "" {
			continue
		}
		c.mu.Lock()
		if c.Holds(w.Workspace, w.Node) {
			c.mu.Unlock()
			continue
		}
		if c.tries == nil {
			c.tries = map[want]*try{}
		}
		t := c.tries[w]
		if t == nil {
			t = &try{folders: map[string]string{}}
			c.tries[w] = t
		}
		due := !t.running && (t.err == "" || t.basis != c.basisOf(w.Workspace) || t.link != c.link(w.Node) || !c.now().Before(t.retryAt))
		if due {
			t.running = true
		}
		c.mu.Unlock()
		if due {
			go c.copy(w, t)
		}
	}
	return nil
}

// copy clones every folder of w's workspace on w.Node and records the copy; failures are retried with a growing wait.
func (c *Copier) copy(w want, t *try) {
	basis, link := c.basisOf(w.Workspace), c.link(w.Node)
	err := c.clone(w, t)
	c.mu.Lock()
	t.running = false
	if err != nil {
		t.err, t.basis, t.link = oneLine(err), basis, link
		if t.delay == 0 {
			t.delay = time.Minute
		} else if t.delay < time.Hour {
			t.delay *= 2
			if t.delay > time.Hour {
				t.delay = time.Hour
			}
		}
		t.retryAt = c.now().Add(t.delay)
		c.mu.Unlock()
		c.log("wscopy: %s on %s: %v", fmt.Sprint(w.Workspace), w.Node, err)
		return
	}
	t.err = ""
	t.delay = 0
	c.mu.Unlock()
	if c.Copied != nil {
		c.Copied(w.Workspace, w.Node)
	}
}

func (c *Copier) clone(w want, t *try) error {
	site, err := team.SiteOf(c.DB, w.Workspace)
	if err != nil {
		return err
	}
	origins, err := c.originsOf(w.Workspace)
	if err != nil {
		return err
	}
	if have, ok, err := team.CopyFolders(c.DB, w.Workspace, w.Node); err != nil {
		return err
	} else if ok {
		for f, to := range have { // what an earlier copy made stays: only the folders added since are cloned
			if t.folders[f] == "" {
				t.folders[f] = to
			}
		}
	}
	on := c.Local
	if w.Node != c.Self {
		if on, err = c.Machine(w.Node); err != nil {
			return err
		}
	}
	suffix := suffixOf(w.Node)
	for _, f := range site.Folders {
		if t.folders[f] != "" {
			continue
		}
		url := origins[f]
		if err := projectdir.CheckURL(url); err != nil {
			return err
		}
		// A folder of its own name per machine: desks are kept by their paths, which two machines of one home would otherwise share.
		made, err := on.Project("make", map[string]any{"name": nameOf(url) + "-" + suffix, "taken": []any{}}, 30*time.Second)
		if err != nil {
			return err
		}
		top, _ := made["top"].(string)
		folderMade, _ := made["made"].(bool)
		if _, err := on.Project("clone", map[string]any{"url": url, "path": top}, projectdir.CloneLimit+30*time.Second); err != nil {
			_, _ = on.Project("undo", map[string]any{"path": top, "folder_made": folderMade}, 30*time.Second)
			return err
		}
		t.folders[f] = top
	}
	return team.KeepCopy(c.DB, w.Workspace, w.Node, t.folders, c.now().Unix())
}

// suffixOf is a short word of node's id to tell its copies' folders apart: its first letters and digits.
func suffixOf(node string) string {
	var b strings.Builder
	for _, r := range node {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
		if b.Len() == 6 {
			break
		}
	}
	if b.Len() == 0 {
		return "copy"
	}
	return b.String()
}

func oneLine(err error) string {
	s := strings.Join(strings.Fields(err.Error()), " ")
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}

// Local is the main computer's own projects folder as a Remote: make and clone and undo, as a runner does them for itself.
type Local struct {
	Projects, MachineName string
}

func (l Local) Name() string { return l.MachineName }

func (l Local) Project(op string, p map[string]any, wait time.Duration) (map[string]any, error) {
	str := func(k string) string { s, _ := p[k].(string); return s }
	switch op {
	case "make":
		top, made, err := projectdir.Make(l.Projects, str("name"), l.MachineName, func(string) (bool, error) { return false, nil })
		if err != nil {
			return nil, err
		}
		return map[string]any{"top": top, "made": made}, nil
	case "clone":
		ctx, cancel := context.WithTimeout(context.Background(), wait)
		defer cancel()
		if err := projectdir.Clone(ctx, str("url"), str("path")); err != nil {
			return nil, err
		}
		return map[string]any{"path": str("path")}, nil
	case "undo":
		folderMade, _ := p["folder_made"].(bool)
		const gitMade = false // a copy's folder is made by make and cloned into whole: no .git of its own is left to take back
		projectdir.Undo(str("path"), gitMade, folderMade)
		return map[string]any{"accepted": true}, nil
	}
	return nil, fmt.Errorf("a copy is made with make, clone and undo, not %s", op)
}

// nameOf is the name a clone of url is folded under: its repository's.
func nameOf(url string) string {
	if n := projectdir.RepoName(url); n != "" {
		return n
	}
	return "project"
}
