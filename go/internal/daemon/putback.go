package daemon

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/internal/setaside"
	"github.com/handline/handline/go/protocol/rpc"
)

// putBackEvery is how often the master looks for a linked machine whose heartbeat says it keeps a board set aside.
const putBackEvery = 30 * time.Second

// linkSource is the board a runner set aside, read over its link (runner.set_aside).
type linkSource struct {
	call  func(method string, p map[string]any) (map[string]any, error)
	board string // as the runner names it, from its first answer
}

func (l *linkSource) ask(p map[string]any) ([]setaside.Row, error) {
	got, err := l.call("runner.set_aside", p)
	if err != nil {
		return nil, err
	}
	l.board, _ = got["board"].(string)
	b, err := json.Marshal(got["rows"])
	if err != nil {
		return nil, err
	}
	var rows []setaside.Row
	if err := json.Unmarshal(b, &rows); err != nil {
		return nil, fmt.Errorf("the runner's set-aside rows: %w", err)
	}
	return rows, nil
}

func (l *linkSource) Rows(table string, before int64, limit int) ([]setaside.Row, error) {
	return l.ask(map[string]any{"table": table, "before": before, "limit": limit})
}

func (l *linkSource) Dones(since, after int64, limit int) ([]setaside.Row, error) {
	return l.ask(map[string]any{"table": asideboard.Dones, "since": since, "after": after, "limit": limit})
}

// putBackLoop puts back, on this board, what a linked machine's set-aside board holds that this board lacks, while its heartbeat says
// it keeps one. A board is read again only after this daemon restarts or the machine sets another aside: it does not change.
func (d *Daemon) putBackLoop() {
	defer d.wg.Done()
	t := time.NewTicker(putBackEvery)
	defer t.Stop()
	settled := map[string]bool{} // node@since
	for {
		select {
		case <-d.stop:
			return
		case <-t.C:
		}
		for _, node := range d.nodes.Linked() {
			b, _, ok := d.nodes.Heard(node)
			if !ok || b.SetAside == nil {
				continue
			}
			key := fmt.Sprintf("%s@%d", node, b.SetAside.Since)
			if settled[key] {
				continue
			}
			settled[key] = d.putBackFrom(node, func(method string, p map[string]any) (map[string]any, error) {
				return d.nodes.Call(node, method, p)
			})
		}
	}
}

// putBackFrom puts back every item of node's set-aside board, read over call, and tells nodes.changed when one went in; true once
// nothing is left to try there. The board is read before this board's writes are entered, so a slow link holds no handover.
func (d *Daemon) putBackFrom(node string, call func(method string, p map[string]any) (map[string]any, error)) bool {
	src := &linkSource{call: call}
	var l setaside.Listing
	var put, refused []setaside.Result
	_, err := src.Rows(setaside.Tasks, 0, 1) // names the board
	board := node + ":" + src.board
	if err == nil {
		l, err = setaside.List(d.db, src, board)
	}
	if err == nil && len(l.Items) > 0 {
		if d.master.writes.Enter() != nil {
			return false
		}
		put, refused, err = setaside.PutBackListed(d.db, board, l)
		d.master.writes.Leave()
	}
	if len(put) > 0 {
		d.cfg.Log("  put back from %s's set-aside board %s: %d items, %d refused", node, src.board, len(put), len(refused))
		d.nodesChanged()
	}
	if err != nil {
		d.cfg.Log("  put back from %s: %v", node, err)
		var re *rpc.Error // a refusal (no board there, or not a copy of this one) is its answer
		return errors.As(err, &re) && re.Code == "refused"
	}
	return true
}
