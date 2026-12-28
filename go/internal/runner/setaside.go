package runner

import (
	"path/filepath"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/protocol/rpc"
)

// setAside is runner.set_aside: rows of the board this machine set aside when a newer master outranked it, for the master to put
// back what it lacks. table is one of asideboard's tables, newest first below before, or Dones from since above id after; the answer
// names the board.
func (r *Runner) setAside(p map[string]any) (any, error) {
	if r.cfg.DBFile == "" {
		return nil, rpc.Refused("no board is set aside here", "board", "")
	}
	file, ok := asideboard.Find(r.cfg.Home, filepath.Dir(r.cfg.DBFile))
	if !ok {
		return nil, rpc.Refused("no board is set aside here", "board", "")
	}
	table, _ := p["table"].(string)
	before, _ := rpc.AsInt(p["before"])
	since, _ := rpc.AsInt(p["since"])
	after, _ := rpc.AsInt(p["after"])
	limit, _ := rpc.AsInt(p["limit"])
	n := int(min(max(limit, 1), 1000))
	db, err := asideboard.Open(file)
	if err != nil {
		return nil, err
	}
	defer db.Close()
	var rows []asideboard.Row
	if table == asideboard.Dones {
		rows, err = asideboard.DonesSince(db, since, after, n)
	} else {
		rows, err = asideboard.Read(db, asideboard.Stores(filepath.Dir(r.cfg.DBFile)), table, before, n)
	}
	if err != nil {
		return nil, err
	}
	return map[string]any{"board": filepath.Base(file), "rows": rows}, nil
}
