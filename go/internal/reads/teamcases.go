package reads

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
)

// teamCases is team.cases: every shipped case by name without its text, or with name the one case with it.
func (e *Env) teamCases(_ *rpc.Conn, params map[string]any) (any, error) {
	name, err := optStr(params, "name")
	if err != nil {
		return nil, rpc.BadParam("name is a string", "name")
	}
	row := func(c team.Case) map[string]any {
		return map[string]any{"name": c.Name, "title": c.Title, "line": c.Line}
	}
	if name != nil {
		c, ok := team.CaseNamed(*name)
		if !ok {
			nf := rpc.NotFoundError("no team case " + *name + ": hl team cases lists them")
			nf.Data = map[string]any{"what": "case", "name": *name}
			return nil, nf
		}
		r := row(c)
		r["text"] = c.Text
		return map[string]any{"cases": []any{r}}, nil
	}
	out := []any{}
	for _, c := range team.Cases() {
		out = append(out, row(c))
	}
	return map[string]any{"cases": out}, nil
}
