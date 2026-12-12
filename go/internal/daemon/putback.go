package daemon

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/asideboard"
	"github.com/handline/handline/go/internal/setaside"
	"github.com/handline/handline/go/protocol/rpc"
)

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

// asideOf is the set-aside board of device's machine, over its link, and the name put_back keeps it by: its node and file.
func (d *Daemon) asideOf(p map[string]any) (*linkSource, string, error) {
	device, ok := p["device"].(string)
	if !ok {
		return nil, "", rpc.BadRequestError("device is a string", "device", rpc.InvalidParams)
	}
	node, err := d.nodeOfDevice(device)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", rpc.Refused("only a Mac or a server that joined keeps a board set aside", "kind", "")
	} else if err != nil {
		return nil, "", fmt.Errorf("the node of device %s: %w", device, err)
	}
	if _, err := d.nodes.Runner(node); err != nil {
		return nil, "", rpc.Refused("it is not linked to this master now", "node", "")
	}
	src := &linkSource{call: func(method string, p map[string]any) (map[string]any, error) { return d.nodes.Call(node, method, p) }}
	if _, err := src.Rows(setaside.Tasks, 0, 1); err != nil { // names the board, or refuses when there is none
		return nil, "", err
	}
	return src, node + ":" + src.board, nil
}

// setAsideList is device.set_aside: what the board that device's machine set aside holds that this board lacks.
func (d *Daemon) setAsideList(_ *rpc.Conn, p map[string]any) (any, error) {
	src, board, err := d.asideOf(p)
	if err != nil {
		return nil, err
	}
	l, err := setaside.List(d.db, src, board)
	if err != nil {
		return nil, err
	}
	return map[string]any{"board": src.board, "split": l.Split, "items": l.Items}, nil
}

// putBack is device.put_back: the picked items of that board entered on this one.
func (d *Daemon) putBack(_ *rpc.Conn, p map[string]any) (any, error) {
	var picks []setaside.Pick
	b, err := json.Marshal(p["items"])
	if err == nil {
		err = json.Unmarshal(b, &picks)
	}
	if err != nil || len(picks) == 0 {
		return nil, rpc.BadRequestError("items is a list of {kind, id}", "items", rpc.InvalidParams)
	}
	src, board, err := d.asideOf(p)
	if err != nil {
		return nil, err
	}
	put, refused, err := setaside.PutBack(d.db, src, board, picks)
	if err != nil {
		return nil, err
	}
	return map[string]any{"put": put, "refused": refused}, nil
}
