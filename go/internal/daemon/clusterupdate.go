package daemon

// A cluster update: an Update pressed anywhere takes every machine to the cluster's newest version, the master first and the others
// after it. The master keeps it in meta, so it outlives the master's own restart, until each machine online at the press runs that
// version, or fails the ones that do not within the wait.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/nodes"
)

const (
	clusterUpdateKey = "cluster_update"
	// clusterUpdateWait is how long a cluster update waits for every machine.
	clusterUpdateWait  = 15 * time.Minute
	clusterUpdateEvery = 5 * time.Second
	// autoUpdateEvery spaces the master's own Auto installs, which its app refuses while a window is open.
	autoUpdateEvery = time.Minute
)

// clusterUpdate is one cluster update: the version it takes every machine to, when it was pressed, the machines it waits for, and,
// once it gave up, when and the ones that did not get there.
type clusterUpdate struct {
	ID       int64           `json:"id"` // one press's own, so an undo or a step never takes another press's
	To       string          `json:"to"`
	Started  int64           `json:"started"`
	Machines []string        `json:"machines"`
	Ended    int64           `json:"ended,omitempty"`
	Failed   []failedMachine `json:"failed,omitempty"`
	// Shares is the highest download percent each machine told since the press, and Arrived the machines seen on To: kept with the
	// update and only ever raised, so its pct never goes back when an app quits to install, a heartbeat tells none or the master
	// starts again.
	Shares  map[string]int `json:"shares,omitempty"`
	Arrived []string       `json:"arrived,omitempty"`
}

type failedMachine struct {
	Node   string `json:"node"`
	Name   string `json:"name"`
	Reason string `json:"reason"`
}

// updates is the daemon's cluster update, read from meta once and written back at each change.
type updates struct {
	mu       sync.Mutex
	loaded   bool
	cur      *clusterUpdate
	pending  string    // the machines last told as updating, so a change is told once
	autoTry  time.Time // the last Auto install asked of this Mac's app
	autoWhat string
	autoBusy bool // an Auto ask waits for the app's answer
}

// Lock order: a heartbeat answer holds the nodes registry's update lock when it asks updatingTo, so d.upd.mu is taken after it and no
// nodes call is made under d.upd.mu.

// clusterUpdate is the cluster update kept, nil for none.
func (d *Daemon) clusterUpdate() *clusterUpdate {
	d.upd.mu.Lock()
	defer d.upd.mu.Unlock()
	d.loadUpdate()
	if d.upd.cur == nil {
		return nil
	}
	u := *d.upd.cur
	return &u
}

// loadUpdate reads the kept cluster update once; d.upd.mu is held.
func (d *Daemon) loadUpdate() {
	if d.upd.loaded {
		return
	}
	var raw *string
	err := d.db.QueryRowContext(context.Background(), "SELECT value FROM meta WHERE name = ?", clusterUpdateKey).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return // read again at the next ask
	}
	d.upd.loaded = true
	if raw == nil {
		return
	}
	var u clusterUpdate
	if json.Unmarshal([]byte(*raw), &u) == nil && u.To != "" {
		d.upd.cur = &u
	}
}

// keepUpdate writes u as the cluster update, nil for none; d.upd.mu is held.
func (d *Daemon) keepUpdate(u *clusterUpdate) {
	d.upd.cur, d.upd.pending = u, ""
	value := ""
	if u != nil {
		b, _ := json.Marshal(u)
		value = string(b)
	}
	if err := db.SetMeta(d.db, clusterUpdateKey, value); err != nil {
		d.cfg.Log("update: the cluster update was not kept: %v", err)
	}
}

// updatingTo is the version a cluster update under way takes every machine to, "" for none.
func (d *Daemon) updatingTo() string {
	if u := d.clusterUpdate(); u != nil && u.Ended == 0 {
		return u.To
	}
	return ""
}

// clusterNewest is the newest release in the cluster: this build's, the one this Mac's app's channel has, and each online lent Mac's
// app's, pre-releases left out; "" when this build is no release.
func (d *Daemon) clusterNewest() string {
	newest := nodes.Release(d.nodes.Version)
	if newest == "" {
		return ""
	}
	for _, v := range append(d.nodes.AppVersions(), d.app.readyVersion()) {
		if !strings.Contains(nodes.Release(v), "-") && nodes.Newer(v, newest) {
			newest = nodes.Release(v)
		}
	}
	return newest
}

// newestVersion is the cluster's newest release when newer than this build, "" otherwise: what the master's own Update installs.
func (d *Daemon) newestVersion() string {
	if v := d.clusterNewest(); nodes.Newer(v, d.nodes.Version) {
		return v
	}
	return ""
}

// pressUpdate starts a cluster update to the cluster's newest release, waiting for every machine online now; undo drops it again when
// the press updated nothing, and present takes it to the master's present release when the master's own update was refused. None
// starts on a build that is no release.
func (d *Daemon) pressUpdate() (undo, present func()) {
	to := d.clusterNewest()
	if to == "" {
		return func() {}, func() {}
	}
	machines := []string{d.nodes.Self}
	for _, id := range d.nodeIDs() {
		if id != d.nodes.Self && d.nodes.State(id).Up {
			machines = append(machines, id)
		}
	}
	now := time.Now()
	u := &clusterUpdate{ID: now.UnixNano(), To: to, Started: now.Unix(), Machines: machines}
	d.upd.mu.Lock()
	d.loadUpdate()
	d.keepUpdate(u)
	d.upd.mu.Unlock()
	d.nodesChanged()
	change := func(f func(cur *clusterUpdate) *clusterUpdate) {
		d.upd.mu.Lock()
		mine := d.upd.cur != nil && d.upd.cur.ID == u.ID
		if mine {
			d.keepUpdate(f(d.upd.cur))
		}
		d.upd.mu.Unlock()
		if mine {
			d.nodesChanged()
		}
	}
	undo = func() { change(func(*clusterUpdate) *clusterUpdate { return nil }) }
	present = func() {
		rel := nodes.Release(d.nodes.Version)
		change(func(cur *clusterUpdate) *clusterUpdate {
			v := *cur
			v.To = rel
			return &v
		})
	}
	return undo, present
}

// nodeIDs is every machine of the cluster.
func (d *Daemon) nodeIDs() []string {
	rows, err := d.db.QueryContext(context.Background(), "SELECT id FROM nodes")
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	if rows.Err() != nil {
		return nil
	}
	return out
}

// machineUpdating is whether node has yet to get to to: the master until it runs it or a newer one; another machine until the master
// does, until it is heard since this master started, and while the master's build or release is one it has yet to take.
func (d *Daemon) machineUpdating(node, to string) bool {
	if nodes.Newer(to, d.nodes.Version) {
		return true
	}
	if node == d.nodes.Self {
		return false
	}
	b, _, ok := d.nodes.Heard(node)
	return !ok || d.nodes.UpdateTo(b) != ""
}

// nodeUpdating is whether node is one a cluster update under way waits for.
func (d *Daemon) nodeUpdating(node string) bool {
	u := d.clusterUpdate()
	return u != nil && u.Ended == 0 && slices.Contains(u.Machines, node) && d.machineUpdating(node, u.To)
}

// noteShares raises the shares of the cluster update under way to what each machine it waits for tells now, and marks each one on its
// release as arrived; it returns the update kept, nil for none, and whether a share moved.
func (d *Daemon) noteShares() (*clusterUpdate, bool) {
	u := d.clusterUpdate()
	if u == nil || u.Ended != 0 {
		return u, false
	}
	arrived := map[string]bool{}
	told := map[string]int{}
	for _, n := range u.Machines {
		if !d.machineUpdating(n, u.To) {
			arrived[n] = true
		} else if b, _, ok := d.nodes.Heard(n); ok && downloaded(b) != nil {
			told[n] = *downloaded(b)
		}
	}
	d.upd.mu.Lock()
	defer d.upd.mu.Unlock()
	if d.upd.cur == nil || d.upd.cur.ID != u.ID || d.upd.cur.Ended != 0 {
		return u, false // pressed again, or given up, meanwhile
	}
	v := *d.upd.cur
	v.Shares, v.Arrived = maps.Clone(v.Shares), slices.Clone(v.Arrived)
	moved := false
	for _, n := range v.Machines {
		if arrived[n] && !slices.Contains(v.Arrived, n) {
			v.Arrived, moved = append(v.Arrived, n), true
		}
		if p, ok := told[n]; ok && p > v.Shares[n] {
			if v.Shares == nil {
				v.Shares = map[string]int{}
			}
			v.Shares[n], moved = p, true
		}
	}
	if moved {
		pending := d.upd.pending
		d.keepUpdate(&v)
		d.upd.pending = pending
	}
	out := v
	return &out, moved
}

// updateMoved tells node.status when a machine's share of the cluster update under way rose.
func (d *Daemon) updateMoved() {
	if _, moved := d.noteShares(); moved {
		d.nodesChanged()
	}
}

// progress is how far u is: the machines it waits for, those arrived, and pct, 0 to 100, which counts an arrived one whole and each
// other by its share.
func (u *clusterUpdate) progress() (done, total, pct int) {
	total = len(u.Machines)
	if total == 0 {
		return 0, 0, 0
	}
	sum := 0
	for _, n := range u.Machines {
		if slices.Contains(u.Arrived, n) {
			done++
			sum += 100
		} else {
			sum += u.Shares[n]
		}
	}
	return done, total, sum / total
}

// updateView is node.status's update: the cluster update under way, or the last one that gave up; nil for none.
func (d *Daemon) updateView() any {
	u, _ := d.noteShares()
	if u == nil {
		return nil
	}
	failed := []any{}
	for _, f := range u.Failed {
		failed = append(failed, map[string]any{"node": f.Node, "name": f.Name, "reason": f.Reason})
	}
	done, total, pct := u.progress()
	return map[string]any{"to": u.To, "started": time.Unix(u.Started, 0).UTC().Format(time.RFC3339), "ended": u.Ended != 0, "failed": failed,
		"done": done, "total": total, "pct": pct}
}

// clusterUpdateLoop steps the cluster update, and tells a lent machine's Up turning (checkUp), every clusterUpdateEvery until stop.
func (d *Daemon) clusterUpdateLoop() {
	defer d.wg.Done()
	every := d.cfg.UpdateEvery
	if every <= 0 {
		every = clusterUpdateEvery
	}
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		d.stepUpdate(time.Now())
		d.checkUp()
	}
}

// stepUpdate ends a cluster update every machine got through, gives up one past its wait naming the machines that did not, and tells
// node.status of each change; with none under way, the master starts its own Auto update.
func (d *Daemon) stepUpdate(now time.Time) {
	u, moved := d.noteShares()
	if moved {
		d.nodesChanged()
	}
	if u == nil || u.Ended != 0 {
		d.autoUpdate(now)
		return
	}
	var pending []string
	names := map[string]string{}
	for _, n := range u.Machines {
		if d.machineUpdating(n, u.To) {
			pending = append(pending, n)
			names[n] = d.nodes.NodeName(n)
		}
	}
	d.upd.mu.Lock()
	if d.upd.cur == nil || d.upd.cur.ID != u.ID || d.upd.cur.To != u.To {
		d.upd.mu.Unlock()
		return // pressed again, or retargeted, meanwhile
	}
	told := strings.Join(pending, ",")
	switch {
	case len(pending) == 0:
		d.keepUpdate(nil)
		d.cfg.Log("update: every machine runs %s", u.To)
	case now.Sub(time.Unix(u.Started, 0)) >= clusterUpdateWait:
		u = new(*d.upd.cur) // with the shares told since
		u.Ended = now.Unix()
		for _, n := range pending {
			u.Failed = append(u.Failed, failedMachine{Node: n, Name: names[n],
				Reason: fmt.Sprintf("it did not get to %s in %d minutes", u.To, int(clusterUpdateWait.Minutes()))})
		}
		d.keepUpdate(u)
		d.cfg.Log("update: %s gave up on %s", u.To, told)
	case told == d.upd.pending:
		d.upd.mu.Unlock()
		return
	default:
		d.upd.pending = told
	}
	d.upd.mu.Unlock()
	d.nodesChanged()
}

// autoUpdate is Auto (node_build_auto) on the master: with a newer release in the cluster, its app installs it once no window is open
// there, asked at most once each autoUpdateEvery and one ask at a time, off the step's own goroutine; the other machines follow as they
// do the master's build. It returns once the ask is answered.
func (d *Daemon) autoUpdate(now time.Time) <-chan struct{} {
	done := make(chan struct{})
	to := d.newestVersion()
	if to == "" || d.nodes.BuildAuto == nil || !d.nodes.BuildAuto() {
		close(done)
		return done
	}
	d.upd.mu.Lock()
	if d.upd.autoBusy || to == d.upd.autoWhat && now.Sub(d.upd.autoTry) < autoUpdateEvery {
		d.upd.mu.Unlock()
		close(done)
		return done
	}
	d.upd.autoTry, d.upd.autoWhat, d.upd.autoBusy = now, to, true
	d.upd.mu.Unlock()
	go func() {
		defer close(done)
		_ = d.app.installIdle(to) // refused while a window is open there: asked again later
		d.upd.mu.Lock()
		d.upd.autoBusy = false
		d.upd.mu.Unlock()
	}()
	return done
}
