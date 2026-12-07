// Package worktreepool keeps each agent's worktree: one folder per agent under <repo>.worktrees.noindex, made the first time it starts and
// never lent or renamed, since Claude keeps a conversation under the folder it runs in. The folders are worktree_folders' rows, held by
// their agent for good; the one an agent works in is its agent_state.worktree, and its branch agent_state.branch. With Remove on, a closed
// agent's folder is deleted and made again at the same path when it wakes.
package worktreepool

import (
	"crypto/rand"
	"crypto/sha1"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/scheduler/worktreelock"
	"github.com/handline/handline/go/scheduler/worktreepaths"
)

// Founder is the pin of a folder kept for the founder's own work beside an agent: no agent takes it.
const Founder = "founder"

// RemoveOnSleepKey is the setting that deletes a closed agent's worktree (Pool.RemoveOnSleep); off by default.
const RemoveOnSleepKey = "worktree_remove_on_sleep"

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
	// Base is the ref a new desk and a new branch start from (lifecycle.PickBase over branch, "" the repo's default branch) on g's
	// machine, and why it was chosen.
	Base func(g gitrun.Git, repo, branch string) (ref, why string, err error)
	// Branch is the name of a new branch for agent, the first time it takes a desk without one of its own.
	Branch func(agent string) string
	// Name is the word a new folder of agent's starts with (its name when the folder is made); nil is its key.
	Name func(agent string) string
	// RemoveOnSleep is whether a closed agent's folder is deleted (the setting); nil is never.
	RemoveOnSleep func() bool
	// Making is told before a folder of agent's is made, new or again; nil tells nobody.
	Making func(agent string)
	// Setup runs the project's setup in a desk just made on d, and is what to tell of it ("" for nothing). nil runs none.
	Setup func(agent, repo, desk string, d Disk) string
	// Running is whether a session still runs in desk: no take or give back touches it then. nil reads git's worktree lock there
	// (worktreelock.Held).
	Running func(repo, desk string) bool
	Now     func() time.Time

	mu    sync.Mutex
	locks map[Disk]*sync.Mutex // by machine: two calls on one machine's projects never run at once, and a slow machine holds no other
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

func (p *Pool) running(w at, repo, desk string) bool {
	if p.Running != nil {
		return p.Running(repo, desk)
	}
	return worktreelock.Held(w.d, repo, desk) != ""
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

func (p *Pool) removeOnSleep() bool { return p.RemoveOnSleep != nil && p.RemoveOnSleep() }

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
// own, deleted while it slept), "new", "own" for a folder outside the pool the agent keeps, or "plain folder"; Said is what to tell.
type Taken struct {
	Path, Branch, How string
	Said              []string
}

// plain is whether folder is there and no git checkout's top.
func (w at) plain(folder string) bool {
	if !w.exists(folder) {
		return false
	}
	return !w.path(filepath.Join(folder, ".git")).Exists
}

// Take gives agent its own worktree of repo with its branch checked out: the one it holds (made again at the same path when it was
// deleted), else the free one it used last, else a new <name>-<hex>. It never takes another agent's. why is set, and nothing taken, when
// the branch cannot be checked out (git says why).
func (p *Pool) Take(agent, repo string) (t Taken, why string, err error) {
	return p.TakeFrom(agent, repo, "")
}

// TakeFrom is Take with a new folder and a new branch started from base ("" the repo's default branch). A plain folder (no git) is
// no pool: it is taken as it is, with no branch, and base is not read.
func (p *Pool) TakeFrom(agent, repo, base string) (t Taken, why string, err error) {
	w, why := p.disk(agent)
	if why != "" {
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
	last, branch, err := p.agentRow(agent)
	if err != nil {
		return t, "", err
	}
	own := last != "" && w.exists(last) && !w.known(folders, last)
	if err := w.err(); err != nil {
		return t, "", err
	}
	if own {
		// a folder outside the pool (the repository's own checkout, or one elsewhere) stays the agent's: the pool makes worktrees only
		return Taken{Path: last, Branch: w.head(last), How: "own"}, "", nil
	}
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
		if _, err := p.DB.Exec("INSERT INTO worktree_folders(path, repo, last_used) VALUES(?,?,?)", path, repo, p.now()); err != nil {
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
	if _, err := p.DB.Exec("UPDATE worktree_folders SET holder = ?, last_agent = ?, last_used = ? WHERE path = ?",
		agent, agent, p.now(), t.Path); err != nil {
		return t, "", err
	}
	return t, "", p.setAgent(agent, t.Path, t.Branch)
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
		p.DB.Exec("DELETE FROM worktree_folders WHERE path = ?", t.Path)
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

// Given is what a give back did: Removed is whether the folder was deleted; Committed is the WIP commit made first, "" for none;
// Untracked is the work git cannot simply commit that kept it.
type Given struct {
	Desk, Committed string
	Removed         bool
	Untracked       []string
}

// GiveBack is the close of agent's session in its folder. The folder stays its own; with RemoveOnSleep on it is deleted, after changes to
// tracked files are committed on its branch as "WIP at close (T<task>)", never pushed (a detached HEAD gets a branch first). Untracked
// files or an operation half done keep it: they would be lost.
func (p *Pool) GiveBack(agent string, task int64) (g Given, err error) {
	return p.giveBack(agent, task, "SELECT path, repo FROM worktree_folders WHERE holder = ?", agent)
}

// giveBack is GiveBack of the folder query finds (path, repo), with its machine's pool held.
func (p *Pool) giveBack(agent string, task int64, query string, args ...any) (g Given, err error) {
	if !p.removeOnSleep() {
		return g, nil
	}
	w, why := p.disk(agent)
	if why != "" { // its machine is not reachable now: the folder stays, and a later sweep gives it back
		return g, nil
	}
	defer p.lock(w.d)()
	var path, repo string
	switch err := p.DB.QueryRow(query, args...).Scan(&path, &repo); {
	case err == sql.ErrNoRows:
		return g, nil
	case err != nil:
		return g, err
	}
	g.Desk = path
	if !w.exists(path) || p.running(w, repo, path) {
		return g, nil
	}
	tracked, untracked, why := w.status(path)
	if why != "" {
		return g, fmt.Errorf("%s: %s", path, why)
	}
	if op := w.midOperation(path); op != "" {
		untracked = append(untracked, op) // a rebase, merge or cherry-pick half done is the agent's to finish or abort, never a WIP commit
	}
	if g.Untracked = untracked; len(untracked) > 0 {
		return g, nil
	}
	if tracked {
		if g.Committed, err = p.wip(w, agent, path, task); err != nil {
			return g, err
		}
	}
	if w.head(path) == "" && strings.TrimSpace(w.d.Git(path, gitRead, "for-each-ref", "--count=1", "--contains", "HEAD").Stdout) == "" {
		g.Untracked = []string{"commits on no branch"} // a detached HEAD no ref holds: the folder's reflog is the only trace of them
		return g, nil
	}
	if b := w.head(path); b != "" {
		if _, err := p.DB.Exec("UPDATE agent_state SET branch = ? WHERE agent = ?", b, agent); err != nil {
			return g, err
		}
	}
	// a lock left by the session that closed refuses the remove
	if _, err := worktreelock.Release(w.d, repo, path); err != nil {
		return g, err
	}
	if r := w.d.Git(repo, gitLimit, "worktree", "remove", "--force", path); r.RC != 0 {
		return g, fmt.Errorf("%s: git worktree remove: %s", path, strings.TrimSpace(r.Stderr))
	}
	g.Removed = true
	return g, nil
}

// wip commits every tracked change in desk on agent's branch and is the commit's id.
func (p *Pool) wip(w at, agent, desk string, task int64) (string, error) {
	if w.head(desk) == "" {
		_, branch, err := p.agentRow(agent)
		if err != nil {
			return "", err
		}
		if branch == "" || w.d.Git(desk, gitRead, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch).RC == 0 {
			branch = fmt.Sprintf("%s-wip-%d", agentBranch(p, agent), p.now()) // never moves a branch the detached HEAD is not on
		}
		branch = w.freeName(desk, branch, agent)
		if r := w.d.Git(desk, gitRead, "checkout", "-q", "-b", branch); r.RC != 0 {
			return "", fmt.Errorf("%s: no branch for the WIP commit: %s", desk, strings.TrimSpace(r.Stderr))
		}
	}
	msg := "WIP at close"
	if task > 0 {
		msg = fmt.Sprintf("WIP at close (T%d)", task)
	}
	if r := w.d.Git(desk, gitRead, "add", "-u"); r.RC != 0 {
		return "", fmt.Errorf("%s: git add -u: %s", desk, strings.TrimSpace(r.Stderr))
	}
	if r := w.d.Git(desk, gitLimit, "commit", "-q", "--no-verify", "-m", msg); r.RC != 0 {
		return "", fmt.Errorf("%s: WIP commit: %s", desk, strings.TrimSpace(r.Stderr+r.Stdout))
	}
	return strings.TrimSpace(w.d.Git(desk, gitRead, "rev-parse", "--short", "HEAD").Stdout), nil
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

// Adopt makes every worktree of repo under its worktree folders a desk, as it is (no rename: a session may resume in it). One an agent
// records as its worktree is held by that agent, and its branch becomes the agent's; one no agent records (the founder's own, a retired
// agent's) is pinned to the founder, who lets it go with hl desk unpin. repo is on the machine of agent's project.
func (p *Pool) Adopt(agent, repo string) (added int, err error) {
	w, why := p.disk(agent)
	if why != "" {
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
		path = w.canonical(path)
		if parent := filepath.Dir(path); parent != w.canonical(worktreepaths.Dir(repo)) && parent != w.canonical(repo+".worktrees") {
			continue
		}
		if err := w.err(); err != nil {
			return added, err
		}
		holder, pin := owners[path], ""
		if holder == "" {
			pin = Founder
		}
		res, err := p.DB.Exec("INSERT INTO worktree_folders(path, repo, holder, last_agent, last_used, pinned_to) VALUES(?,?,?,?,?,?) "+
			"ON CONFLICT(path) DO NOTHING", path, repo, nullStr(holder), nullStr(holder), p.now(), nullStr(pin))
		if err != nil {
			return added, err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			continue
		}
		added++
		if b := w.head(path); holder != "" && b != "" {
			if _, err := p.DB.Exec("UPDATE agent_state SET branch = ? WHERE agent = ? AND branch IS NULL", b, holder); err != nil {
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
		if _, err := p.DB.Exec("DELETE FROM worktree_folders WHERE path = ?", f.Path); err != nil {
			return err
		}
	}
	return nil
}

// midOperation names a rebase, merge, cherry-pick or revert left half done in desk, "" for none.
func (w at) midOperation(desk string) string {
	for _, op := range []string{"rebase-merge", "rebase-apply", "MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD"} {
		r := w.d.Git(desk, gitRead, "rev-parse", "--git-path", op)
		path := strings.TrimSpace(r.Stdout)
		if r.RC != 0 || path == "" {
			continue
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(desk, path)
		}
		if w.path(path).Exists {
			return "a " + strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(op, "_HEAD"), "-merge")) + " in progress"
		}
	}
	return ""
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
	query, args := "SELECT path, repo, COALESCE(holder, ''), COALESCE(last_agent, ''), COALESCE(pinned_to, ''), last_used FROM worktree_folders", []any{}
	if repo != "" {
		query, args = query+" WHERE repo = ?", append(args, repo)
	}
	return db.Collect[Folder](q.Query(query+" ORDER BY last_used, path", args...))(func(rows *sql.Rows) (f Folder, err error) {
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
	_, err := p.DB.Exec("INSERT INTO agent_state(agent, state, updated, worktree, branch) VALUES(?,?,?,?,?) "+
		"ON CONFLICT(agent) DO UPDATE SET worktree = excluded.worktree, branch = excluded.branch", agent, "IDLE", p.now(), desk, nullStr(branch))
	return err
}

// status is whether desk has changes to tracked files, and its untracked files (ignored ones are not listed).
func (w at) status(desk string) (tracked bool, untracked []string, why string) {
	r := w.d.Git(desk, gitRead, "status", "--porcelain", "-z")
	if r.RC != 0 {
		return false, nil, "git status: " + strings.TrimSpace(r.Stderr)
	}
	entries := strings.Split(r.Stdout, "\x00")
	for i := 0; i < len(entries); i++ {
		e := entries[i]
		if len(e) < 4 {
			continue
		}
		if strings.HasPrefix(e, "?? ") {
			untracked = append(untracked, e[3:])
			continue
		}
		tracked = true
		if e[0] == 'R' || e[0] == 'C' {
			i++ // a rename or copy's source path follows as its own entry
		}
	}
	return tracked, untracked, ""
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

// GraceS is how long after a take a closed agent keeps its desk: a wake takes the desk before its session starts, and the sweep must not
// give it back in between.
const GraceS = 600

// Sweep gives back the folder of every agent whose session is closed (GiveBack), once its process has let go of it (Running) and GraceS
// has passed since the take. Nothing is done with RemoveOnSleep off.
func (p *Pool) Sweep(now int64) error {
	if !p.removeOnSleep() {
		return nil
	}
	rows, err := p.DB.Query("SELECT f.path, f.holder, COALESCE(s.current_task, 0) FROM worktree_folders f JOIN agent_state s ON s.agent = f.holder "+
		"WHERE COALESCE(s.closed_at, 0) != 0 AND f.last_used < ?", now-GraceS)
	if err != nil {
		return err
	}
	type held struct {
		desk, agent string
		task        int64
	}
	var all []held
	for rows.Next() {
		var h held
		if err := rows.Scan(&h.desk, &h.agent, &h.task); err != nil {
			rows.Close()
			return err
		}
		all = append(all, h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, h := range all {
		// read again under the lock: a wake may have taken the folder (last_used) or started its session since the list above
		_, err := p.giveBack(h.agent, h.task, "SELECT f.path, f.repo FROM worktree_folders f JOIN agent_state s ON s.agent = f.holder "+
			"WHERE f.path = ? AND f.holder = ? AND COALESCE(s.closed_at, 0) != 0 AND f.last_used < ?", h.desk, h.agent, now-GraceS)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", h.agent, err))
		}
	}
	return errors.Join(errs...)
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
