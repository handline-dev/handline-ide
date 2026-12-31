// Package worktreepool keeps each agent's worktree: one folder per agent under <repo>.worktrees.noindex, made the first time it starts and
// never lent or renamed, since Claude keeps a conversation under the folder it runs in. The folders are worktree_folders' rows, held by
// their agent for good; the one an agent works in is its agent_state.worktree, and its branch agent_state.branch. A folder
// that is gone is made again at the same path when its agent wakes.
package worktreepool

import (
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// Founder is the pin of a folder kept for the founder's own work beside an agent: no agent takes it.
const Founder = "founder"

// gitLimit is how long one checkout or worktree add may take; gitRead one read.
const (
	gitLimit = 120 * time.Second
	gitRead  = 15 * time.Second
)

// Pool gives each agent its own worktree. Its calls are serialized: two takes never get the same folder.
type Pool struct {
	DB db.Q
	// Disk is the machine agent's project is on, or why it cannot be reached now; nil is this machine for every agent.
	Disk func(agent string) (d Disk, why string)
	// Repo is the folder of repo (a folder of agent's workspace) that agent's project is in on its machine: a copy of the workspace has its own
	// folders, and wait says that its machine holds none yet (a hold's text); nil is repo as it is.
	Repo func(agent, repo string) (folder, wait string)
	// Base is the ref a new desk and a new branch start from (lifecycle.PickBase over branch, "" the repo's default branch) on g's
	// machine, and why it was chosen.
	Base func(g gitrun.Git, repo, branch string) (ref, why string, err error)
	// Branch is the name of a new branch for agent, the first time it takes a desk without one of its own.
	Branch func(agent string) string
	// Name is the word a new folder of agent's starts with (its name when the folder is made); nil is its key.
	Name func(agent string) string
	// Bring puts the commit sha, held by the claim ref ref, into repo on d's machine: from the main computer's copies when d is this machine,
	// over the link for a runner. why is what keeps it from there (a hold's text for a machine to reach); nil brings nothing.
	Bring func(d Disk, repo, ref, sha string) (why string, err error)
	// BringEdits brings an optional snapshot without holding the start when it cannot be copied.
	BringEdits func(d Disk, repo, ref, sha, base string) error
	// Making is told before a folder of agent's is made, new or again; nil tells nobody.
	Making func(agent string)
	// Setup runs the project's setup in a desk just made on d, and is what to tell of it ("" for nothing). nil runs none.
	Setup func(agent, repo, desk string, d Disk) string
	Now   func() time.Time
	// Log is told of a folder of a workspace that is gone, once each time it goes; nil tells nobody.
	Log func(format string, a ...any)

	mu    sync.Mutex
	locks map[Disk]*sync.Mutex // by machine: two calls on one machine's projects never run at once, and a slow machine holds no other
	gone  map[[2]string]bool   // by node and folder, the folders Missing has told of
}

// lock holds the pool of d's projects until the returned func.
func (p *Pool) lock(d Disk) func() {
	p.mu.Lock()
	if p.locks == nil {
		p.locks = map[Disk]*sync.Mutex{}
	}
	l := p.locks[d]
	if l == nil {
		l = &sync.Mutex{}
		p.locks[d] = l
	}
	p.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// disk is the machine agent's project is on, or why it cannot be reached.
func (p *Pool) disk(agent string) (at, string) {
	if p.Disk == nil {
		return on(Local{}), ""
	}
	d, why := p.Disk(agent)
	if d == nil && why == "" {
		d = Local{}
	}
	return on(d), why
}

// repoOf is repo as agent's project has it on its machine (Pool.Repo), or the wait for its copy.
func (p *Pool) repoOf(agent, repo string) (string, string) {
	if p.Repo == nil {
		return repo, ""
	}
	return p.Repo(agent, repo)
}

func (p *Pool) now() int64 {
	if p.Now != nil {
		return p.Now().Unix()
	}
	return time.Now().Unix()
}

// Folder is one desk.
type Folder struct {
	Path, Repo, Holder, LastAgent, PinnedTo string
	LastUsed                                int64
}

// Taken is the folder a take gave: How is "held" (its own, there), "made again" (its
// own, gone meanwhile), "new", "own" for a folder outside the pool the agent keeps, or "plain folder"; Said is what to tell.
type Taken struct {
	Path, Branch, How string
	Said              []string
	// Repo and Node are the repository the folder is a worktree of as its machine has it, and that machine's node id ("" the main
	// computer): set by TakeAt, which a pinned start records.
	Repo, Node  string
	EditsFailed bool // an optional edit snapshot could not be restored
}

// plain is whether folder is there and no git checkout's top.
func (w at) plain(folder string) bool {
	if !w.exists(folder) {
		return false
	}
	return !w.path(filepath.Join(folder, ".git")).Exists
}

// checkoutOf is whether folder is repo itself or a checkout of repo (a worktree sharing its git directory), on w's machine.
func (w at) checkoutOf(folder, repo string) bool {
	if w.samePath(folder, repo) || !w.exists(repo) { // no repo folder here to compare with
		return true
	}
	gitDir := func(dir string) string {
		r := w.d.Git(dir, gitRead, "rev-parse", "--path-format=absolute", "--git-common-dir")
		if r.RC != 0 {
			return ""
		}
		return w.canonical(strings.TrimSpace(r.Stdout))
	}
	common := gitDir(folder)
	return common != "" && common == gitDir(repo)
}

// TakeFrom is Take with a new folder and a new branch started from base ("" the repo's default branch). A plain folder (no git) is
// no pool: it is taken as it is, with no branch, and base is not read.
func (p *Pool) TakeFrom(agent, repo, base string) (Taken, string, error) {
	return p.in(agent, repo, func(w at, repo string, folders []Folder) (t Taken, why string, err error) {
		last, branch, err := p.agentRow(agent)
		if err != nil {
			return t, "", err
		}
		own := last != "" && w.exists(last) && !w.known(folders, last) && w.checkoutOf(last, repo)
		if err := w.err(); err != nil {
			return t, "", err
		}
		if own {
			// a folder outside the pool (the repository's own checkout, or another checkout of it) stays the agent's: the pool makes
			// worktrees only. A folder that is no checkout of repo (a home folder a launch ran in) is never the agent's work folder.
			return Taken{Path: last, Branch: w.head(last), How: "own"}, "", nil
		}
		if t, why, err = p.take(w, agent, repo, base, last, branch, folders); err != nil || why != "" || t.How == "plain folder" {
			return t, why, err
		}
		return t, "", p.setAgent(agent, t.Path, t.Branch)
	})
}

// TakeBeside is agent's own desk in repo, another folder of its workspace than the one it works in: the one it holds there as it left
// it, else a new one on branch (the name of its branch in its main desk, a new one from repo's default branch; its own name when another
// checkout of repo has branch, as the repository's own has its default). It is held by agent as its main desk is, and never recorded as
// the folder it works in. A plain folder is taken as it is.
func (p *Pool) TakeBeside(agent, repo, branch string) (Taken, string, error) {
	return p.in(agent, repo, func(w at, repo string, folders []Folder) (Taken, string, error) {
		if branch != "" && w.checkedOut(repo, branch) {
			branch = ""
		}
		return p.take(w, agent, repo, "", "", branch, folders)
	})
}

// checkedOut is whether a checkout of repo has branch.
func (w at) checkedOut(repo, branch string) bool {
	r := w.d.Git(repo, gitRead, "worktree", "list", "--porcelain")
	return slices.Contains(strings.Split(r.Stdout, "\n"), "branch refs/heads/"+branch)
}

// Missing is whether repo, a folder of agent's workspace, is not there on the machine of agent's project: no desk is asked for in it and
// no session is given it until it is back. A machine that cannot be asked says nothing is missing.
func (p *Pool) Missing(agent, repo string) bool {
	w, why := p.disk(agent)
	if why != "" {
		return false
	}
	if repo, why = p.repoOf(agent, repo); why != "" {
		return false
	}
	gone := false
	if _, local := w.d.(Local); local { // a folder that cannot be looked at (a permission) is not called gone
		_, err := os.Stat(repo)
		gone = errors.Is(err, fs.ErrNotExist)
	} else if info, err := w.d.Path(repo); err == nil {
		gone = !info.Exists
	}
	key := [2]string{w.d.Node(), repo}
	p.mu.Lock()
	defer p.mu.Unlock()
	if !gone {
		delete(p.gone, key)
		return false
	}
	if !p.gone[key] {
		if p.gone == nil {
			p.gone = map[[2]string]bool{}
		}
		p.gone[key] = true
		if p.Log != nil {
			p.Log("  %s is not there, so no session is given it until it is back", repo)
		}
	}
	return true
}

// in runs take over repo's folders on the machine of agent's project, holding that machine's pool, after the gone ones are forgotten.
func (p *Pool) in(agent, repo string, take func(w at, repo string, folders []Folder) (Taken, string, error)) (t Taken, why string, err error) {
	w, why := p.disk(agent)
	if why != "" {
		return t, why, nil
	}
	if repo, why = p.repoOf(agent, repo); why != "" {
		return t, why, nil
	}
	defer p.lock(w.d)()
	repo = w.canonical(repo)
	if err := w.err(); err != nil {
		return t, "", err
	}
	if err := p.forgetGone(w, repo); err != nil {
		return t, "", err
	}
	folders, err := list(p.DB, repo)
	if err != nil {
		return t, "", err
	}
	return take(w, repo, folders)
}

// take is agent's desk among repo's folders (the one it holds, preferring last; made again when gone, else a new one), with branch
// checked out there, held by agent; a plain repo is taken as it is.
func (p *Pool) take(w at, agent, repo, base, last, branch string, folders []Folder) (t Taken, why string, err error) {
	if w.plain(repo) { // no repo to make a worktree of: the agent works in the folder itself, on no branch
		return Taken{Path: repo, How: "plain folder"}, "", nil
	}
	f := w.mine(folders, agent, last)
	if f != nil && w.exists(f.Path) && w.err() != nil {
		return t, "", w.err()
	}
	switch {
	case f != nil && w.exists(f.Path):
		t.Path, t.How = f.Path, "held"
	case f != nil:
		said, why, err := p.make(w, agent, repo, base, branch, f.Path)
		if err != nil || why != "" {
			return t, why, err
		}
		t.Path, t.How, t.Said = f.Path, "made again", said
	default:
		path, err := p.newPath(w, agent, repo)
		if err != nil {
			return t, "", err
		}
		said, why, err := p.make(w, agent, repo, base, branch, path)
		if err != nil || why != "" {
			return t, why, err
		}
		path = w.canonical(path)
		if err := p.addFolder(path, repo); err != nil {
			return t, "", err
		}
		t.Path, t.How, t.Said = path, "new", said
	}
	switch t.Branch = w.head(t.Path); {
	case t.Branch != "":
	case t.How == "held":
		// its own folder as it left it: a detached HEAD there (a rebase or a bisect under way) is the agent's, and its branch stays on
		// record
		t.Branch = branch
	default:
		if t.Branch, why = p.checkout(w, agent, repo, base, t.Path, branch); why != "" {
			p.unmake(w, repo, t)
			return Taken{}, why, nil
		}
	}
	if err := w.err(); err != nil {
		return t, "", err
	}
	err = p.holdFolder(agent, t.Path)
	return t, "", err
}

func (p *Pool) addFolder(path, repo string) error {
	_, err := p.DB.Exec("INSERT INTO worktree_folders(path, repo, last_used) VALUES(?,?,?)", path, repo, p.now())
	return err
}

func (p *Pool) holdFolder(agent, path string) error {
	_, err := p.DB.Exec("UPDATE worktree_folders SET holder = ?, last_agent = ?, last_used = ? WHERE path = ?", agent, agent, p.now(), path)
	return err
}

// mine is the folder agent holds among folders, the one it records first; nil when it holds none: another agent's folder is never its.
func (w at) mine(folders []Folder, agent, last string) *Folder {
	var held *Folder
	for i, f := range folders {
		if f.Holder != agent {
			continue
		}
		if held == nil || w.samePath(f.Path, last) {
			held = &folders[i]
		}
	}
	return held
}

// unmake takes away a folder t made whose branch could not be checked out, so the next take makes it again rather than leave it
// behind: a new one leaves the pool too.
func (p *Pool) unmake(w at, repo string, t Taken) {
	if t.How != "new" && t.How != "made again" {
		return
	}
	w.d.Git(repo, gitLimit, "worktree", "remove", "--force", t.Path)
	if t.How == "new" {
		_ = Forget(p.DB, t.Path) // the next take's forgetGone drops a row left behind
	}
}

// newPath is a folder for agent no one has: <name>-<six hex digits> beside repo's other worktrees.
func (p *Pool) newPath(w at, agent, repo string) (string, error) {
	name := agent
	if p.Name != nil {
		if n := p.Name(agent); n != "" {
			name = n
		}
	}
	dir := worktreepaths.Dir(repo)
	for {
		b := make([]byte, 3)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		path := filepath.Join(dir, name+"-"+hex.EncodeToString(b))
		if w.path(path).Exists {
			if err := w.err(); err != nil {
				return "", err
			}
			continue
		}
		return path, nil
	}
}

// make adds a worktree at path, at agent's branch when it has one (git forgets a deleted folder first, so the branch is free), else at
// the base ref, and runs the project's setup in it.
func (p *Pool) make(w at, agent, repo, base, branch, path string) (said []string, why string, err error) {
	if p.Making != nil {
		p.Making(agent)
	}
	// a lock a session that is gone left on the path keeps git's entry for it, and with it the branch, from the prune
	if _, err := worktreelock.Release(w.d, repo, path); err != nil {
		return nil, "", err
	}
	w.d.Git(repo, gitRead, "worktree", "prune")
	ref, how := branch, "its branch"
	if branch == "" || w.d.Git(repo, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).RC != 0 {
		if p.Base == nil {
			return nil, "no base to make a worktree from", nil
		}
		if ref, how, err = p.Base(w.d, repo, base); err != nil || ref == "" {
			return nil, how, err
		}
	}
	return p.add(w, agent, repo, ref, how, path)
}

// add makes the worktree at path from ref (how it was chosen, for what to tell) and runs the project's setup in it.
func (p *Pool) add(w at, agent, repo, ref, how, path string) (said []string, why string, err error) {
	if err := w.d.MkdirAll(filepath.Dir(path)); err != nil {
		return nil, "", err
	}
	if r := w.d.Git(repo, gitLimit, "worktree", "add", "--detach", path, ref); r.RC != 0 {
		return nil, fmt.Sprintf("could not make %s from %s: %s", path, ref, strings.TrimSpace(r.Stderr)), nil
	}
	said = append(said, fmt.Sprintf("made %s from %s (%s)", path, ref, how))
	if p.Setup != nil {
		if s := p.Setup(agent, repo, path, w.d); s != "" {
			said = append(said, s)
		}
	}
	return said, "", nil
}

// checkout puts agent's branch in desk: the one it has, else a new one from the base. A branch checked out in another desk is not
// forced: git refuses, and that is the why.
func (p *Pool) checkout(w at, agent, repo, base, desk, branch string) (string, string) {
	if branch != "" && w.head(desk) == branch {
		return branch, ""
	}
	if branch != "" && w.d.Git(repo, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).RC == 0 {
		if r := w.d.Git(desk, gitLimit, "checkout", "-q", branch); r.RC != 0 {
			return "", fmt.Sprintf("could not check out %s in %s: %s", branch, desk, strings.TrimSpace(r.Stderr))
		}
		return branch, ""
	}
	if branch == "" {
		// none on record (before the pool, an agent's branch was named after its key): an existing one is its own, never left behind
		for _, b := range []string{agent, agentBranch(p, agent), hashed(agentBranch(p, agent), agent)} {
			if w.d.Git(repo, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+b).RC == 0 {
				return p.checkout(w, agent, repo, base, desk, b)
			}
		}
		branch = agentBranch(p, agent)
	}
	if p.Base == nil {
		return "", "no base to start " + branch + " from"
	}
	ref, how, err := p.Base(w.d, repo, base)
	if err != nil || ref == "" {
		if err != nil {
			how = err.Error()
		}
		return "", fmt.Sprintf("no base for %s: %s", branch, how)
	}
	branch = w.freeName(repo, branch, agent)
	if r := w.d.Git(desk, gitLimit, "checkout", "-q", "-b", branch, ref); r.RC != 0 {
		return "", fmt.Sprintf("could not start %s from %s in %s: %s", branch, ref, desk, strings.TrimSpace(r.Stderr))
	}
	return branch, ""
}

// freeName is branch when git can make it in repo, else one it can: a ref named like a folder of it (a branch "team" in the way of
// "team/agent") or under it blocks the name, so the slashes become dashes and a short hash of agent keeps it the agent's own.
func (w at) freeName(repo, branch, agent string) string {
	if !w.blocked(repo, branch) {
		return branch
	}
	return hashed(branch, agent)
}

// hashed is branch with its slashes as dashes and a short hash of agent after it.
func hashed(branch, agent string) string {
	sum := sha1.Sum([]byte(agent))
	return strings.ReplaceAll(branch, "/", "-") + "-" + hex.EncodeToString(sum[:3])
}

// blocked is whether a ref in repo keeps git from making branch: one named like a folder above it, or a folder of refs at its name.
func (w at) blocked(repo, branch string) bool {
	for i, c := range branch {
		if c == '/' && w.d.Git(repo, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch[:i]).RC == 0 {
			return true
		}
	}
	return strings.TrimSpace(w.d.Git(repo, gitRead, "for-each-ref", "--count=1", "--format=%(refname)", "refs/heads/"+branch+"/").Stdout) != ""
}

func agentBranch(p *Pool, agent string) string {
	if p.Branch != nil {
		return p.Branch(agent)
	}
	return agent
}

// Pin keeps desk for who (an agent key or Founder) and nobody else; "" lets it go to anyone.
func Pin(q db.Q, desk, who string) error {
	r, err := q.Exec("UPDATE worktree_folders SET pinned_to = ? WHERE path = ?", nullStr(who), canonical(desk))
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return fmt.Errorf("%s is not a desk", desk)
	}
	return nil
}

// Adopt makes every worktree of repo a desk, as it is (no rename: a session may resume in it), those outside its worktree folders too
// (a Claude Code subagent's under .claude/worktrees, one made by hand); only the repo's own checkout is not one. One an agent
// records as its worktree is held by that agent, and its branch becomes the agent's; one no agent records (a side worktree, a retired
// agent's) has no holder and no pin, so the worktree clean removes it once it is done with. Only hl desk pin keeps a folder for the founder. repo is on the machine of agent's project.
func (p *Pool) Adopt(agent, repo string) (added int, err error) {
	w, why := p.disk(agent)
	if why != "" {
		return 0, errors.New(why)
	}
	if repo, why = p.repoOf(agent, repo); why != "" {
		return 0, errors.New(why)
	}
	defer p.lock(w.d)()
	repo = w.canonical(repo)
	r := w.d.Git(repo, gitRead, "worktree", "list", "--porcelain")
	if r.RC != 0 {
		return 0, fmt.Errorf("%s: git worktree list: %s", repo, strings.TrimSpace(r.Stderr))
	}
	owners, err := p.recorded(w)
	if err != nil {
		return 0, err
	}
	for _, line := range strings.Split(r.Stdout, "\n") {
		path, ok := strings.CutPrefix(line, "worktree ")
		if !ok {
			continue
		}
		if path = w.canonical(path); path == repo {
			continue
		}
		if err := w.err(); err != nil {
			return added, err
		}
		holder := owners[path]
		res, err := p.DB.Exec("INSERT INTO worktree_folders(path, repo, holder, last_agent, last_used) VALUES(?,?,?,?,?) "+
			"ON CONFLICT(path) DO NOTHING", path, repo, nullStr(holder), nullStr(holder), p.now())
		if err != nil {
			return added, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		added++
		if b := w.head(path); holder != "" && b != "" {
			if err := db.SetBranchIfNone(p.DB, holder, b); err != nil {
				return added, err
			}
		}
	}
	return added, nil
}

// recorded is each agent's worktree, by real path.
func (p *Pool) recorded(w at) (map[string]string, error) {
	rows, err := p.DB.Query("SELECT agent, COALESCE(worktree, '') FROM agent_state")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	first := map[string]string{}
	for rows.Next() {
		var agent, wt string
		if err := rows.Scan(&agent, &wt); err != nil {
			return nil, err
		}
		if path := worktreepaths.RecordedPath(wt); path != "" {
			first[w.canonical(path)] = agent
		}
	}
	return first, rows.Err()
}

// forgetGone takes out of the pool every folder of repo that no agent holds and is gone, and has git forget it. A held one stays: its
// agent's wake makes it again at the same path.
func (p *Pool) forgetGone(w at, repo string) error {
	folders, err := list(p.DB, repo)
	if err != nil {
		return err
	}
	pruned := false
	for _, f := range folders {
		if f.Holder != "" || w.exists(f.Path) {
			continue
		}
		if !pruned {
			w.d.Git(repo, gitRead, "worktree", "prune")
			pruned = true
		}
		if err := Forget(p.DB, f.Path); err != nil {
			return err
		}
	}
	return nil
}

// Forget takes the folder at path out of the pool.
func Forget(q db.Q, path string) error {
	_, err := q.Exec("DELETE FROM worktree_folders WHERE path = ?", path)
	return err
}

// List is repo's desks ("" for every repo's), the one used longest ago first.
func List(q db.Q, repo string) ([]Folder, error) {
	if repo != "" {
		repo = canonical(repo)
	}
	return list(q, repo)
}

// list is List of repo as the pool records it, its links already resolved on its machine.
func list(q db.Q, repo string) ([]Folder, error) {
	query, args := sqltext.SQL("SELECT path, repo, COALESCE(holder, ''), COALESCE(last_agent, ''), COALESCE(pinned_to, ''), last_used FROM worktree_folders"), []any{}
	if repo != "" {
		query, args = query+" WHERE repo = ?", append(args, repo)
	}
	return db.Collect[Folder](q.Query(string(query+" ORDER BY last_used, path"), args...))(func(rows *sql.Rows) (f Folder, err error) {
		return f, rows.Scan(&f.Path, &f.Repo, &f.Holder, &f.LastAgent, &f.PinnedTo, &f.LastUsed)
	})
}

func (p *Pool) agentRow(agent string) (last, branch string, err error) {
	var wt, b sql.NullString
	err = p.DB.QueryRow("SELECT worktree, branch FROM agent_state WHERE agent = ?", agent).Scan(&wt, &b)
	if err == sql.ErrNoRows {
		return "", "", nil
	}
	return worktreepaths.RecordedPath(wt.String), b.String, err
}

func (p *Pool) setAgent(agent, desk, branch string) error {
	return db.SetDesk(p.DB, agent, desk, branch, p.now())
}

// head is the branch checked out in desk, "" for a detached HEAD.
func (w at) head(desk string) string {
	r := w.d.Git(desk, gitRead, "symbolic-ref", "--short", "-q", "HEAD")
	if r.RC != 0 {
		return ""
	}
	return strings.TrimSpace(r.Stdout)
}

func (w at) exists(path string) bool {
	return w.path(path).Dir
}

func (w at) known(folders []Folder, path string) bool {
	for _, f := range folders {
		if w.samePath(f.Path, path) {
			return true
		}
	}
	return false
}

func (w at) samePath(a, b string) bool { return w.canonical(a) == w.canonical(b) }

// canonical is p with its links resolved on w's machine, as far as it exists.
func (w at) canonical(p string) string { return w.path(p).Real }

// canonical is p with its links resolved on this machine (macOS's /var is /private/var), as far as it exists.
func canonical(p string) string { return worktreelock.Real(p) }

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Find is the desk named by its path or its folder's name (desk-3); a name two projects share is not enough.
func Find(q db.Q, desk string) (string, error) {
	if filepath.IsAbs(desk) {
		var path string
		if err := q.QueryRow("SELECT path FROM worktree_folders WHERE path = ?", canonical(desk)).Scan(&path); err != nil {
			return "", fmt.Errorf("%s is not a desk", desk)
		}
		return path, nil
	}
	rows, err := q.Query("SELECT path FROM worktree_folders")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var found []string
	for rows.Next() {
		var path string
		if err := rows.Scan(&path); err != nil {
			return "", err
		}
		if filepath.Base(path) == desk {
			found = append(found, path)
		}
	}
	switch {
	case rows.Err() != nil:
		return "", rows.Err()
	case len(found) == 0:
		return "", fmt.Errorf("no desk is named %s", desk)
	case len(found) > 1:
		return "", fmt.Errorf("%d desks are named %s: give its path", len(found), desk)
	}
	return found[0], nil
}
