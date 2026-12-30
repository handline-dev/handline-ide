package adminwrites

import (
	"fmt"

	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/protocol/rpc"
)

// setup.scan and setup.bring: the Bring your setup card, the person's own ~/.claude and ~/.codex copied into the shared folder.

func (e *Env) setupScan(*rpc.Conn, map[string]any) (any, error) {
	kinds, err := team.ScanSetup(e.Home, agent.UserHome())
	if err != nil {
		return nil, refused(err.Error(), "")
	}
	out := []any{}
	for _, k := range kinds {
		items := []any{}
		for _, it := range k.Items {
			keys := it.Keys
			if keys == nil {
				keys = []string{}
			}
			items = append(items, map[string]any{"id": it.ID, "name": it.Name, "from": it.From, "detail": it.Detail, "ticked": it.Ticked,
				"needs_key": it.NeedsKey, "keys": keys, "same_name": it.SameName})
		}
		out = append(out, map[string]any{"kind": k.Kind, "count": k.Count, "items": items})
	}
	cfg, _ := config.Load(e.Home)
	return map[string]any{"kinds": out, "recent_asks": settingsreg.OnIn(cfg, "recent_asks")}, nil
}

func (e *Env) setupBring(c *rpc.Conn, p map[string]any) (any, error) {
	list, ok := p["items"].([]any)
	if !ok || len(list) == 0 {
		return nil, rpc.BadParam("items is a list of the ids setup.scan answered", "items")
	}
	ids := make([]string, 0, len(list))
	for _, v := range list {
		id, ok := v.(string)
		if !ok || id == "" {
			return nil, rpc.BadParam("items is a list of the ids setup.scan answered", "items")
		}
		ids = append(ids, id)
	}
	brought, keys, err := team.BringSetup(e.Home, agent.UserHome(), ids)
	if err != nil && len(brought) == 0 {
		return nil, refused(err.Error(), "")
	}
	said := fmt.Sprintf("brought %d of your setup into Handline", len(brought))
	if err != nil {
		said += "; stopped at " + err.Error()
	}
	if brought == nil {
		brought = []string{}
	}
	if keys == nil {
		keys = []string{}
	}
	return wrote(c, said, map[string]any{"brought": brought, "keys": keys})
}
