package placement

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"
)

func (p *Placer) baseNeed(agent string) (need, bool, error) {
	n := need{machine: p.Reg.Self, cli: team.DefaultVendor}
	key, err := paths.AgentKeyIn(p.DB, agent)
	if err != nil || key == "" {
		return n, false, err
	}
	n.agent = key
	_, id, ok := actor.Parse(key)
	if !ok {
		return n, false, fmt.Errorf("%s is not an agent's key", key)
	}
	of, err := paths.KnowsAs(p.DB, key)
	if err != nil {
		return n, false, err
	}
	_, ofID, ok := actor.Parse(of)
	if !ok {
		return n, false, fmt.Errorf("%s is not an agent's key", of)
	}
	ws, machine, wsName, vendor, err := p.readNeedWorkspace(ofID, id)
	if errors.Is(err, sql.ErrNoRows) {
		return n, false, nil
	}
	if err != nil {
		return n, false, err
	}
	if ws.Valid {
		n.workspace, n.wsID = actor.Key(actor.Workspace, ws.Int64), ws.Int64
	}
	if machine.String != "" {
		n.machine = machine.String
	}
	n.home, n.wsName = n.machine, wsName.String
	if vendor.String != "" {
		n.cli = vendor.String
	}
	return n, true, nil
}
