package reads

import (
	"sort"

	"github.com/handline/handline/go/data/team/templates"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/cronspec"
)

// teamTemplates is team.templates: the whole shipped catalogue, which is small, so a client searches it itself.
func (e *Env) teamTemplates(_ *rpc.Conn, _ map[string]any) (any, error) {
	c := teamcatalogue.Shipped()
	schedules := func(list []templates.Schedule) []any {
		out := []any{}
		for _, s := range list {
			sentence, _ := cronspec.Describe(s.Cron)
			out = append(out, map[string]any{"id": cronspec.SID(cronspec.Schedule{Cron: s.Cron, Message: s.Message}), "cron": s.Cron, "sentence": sentence, "message": s.Message})
		}
		return out
	}
	tags := []any{}
	for _, facet := range []struct {
		name  string
		label map[string]string
	}{{"make", c.Tags.Make}, {"work", c.Tags.Work}, {"size", c.Tags.Size}} {
		keys := make([]string, 0, len(facet.label))
		for k := range facet.label {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			tags = append(tags, map[string]any{"key": k, "label": facet.label[k], "facet": facet.name})
		}
	}
	teams := []any{}
	for _, t := range c.Teams {
		agents := []any{}
		for _, a := range t.Agents {
			job, _ := c.Job(a.Job)
			agents = append(agents, map[string]any{"job": a.Job, "title": job.Title, "name": a.Name, "owns": a.Owns, "does": a.Does,
				"does_not": job.DoesNot, "work_from": job.WorkFrom, "schedules": schedules(a.Schedules)})
		}
		all := append(append(append([]string{}, t.Tags...), t.WorkTags...), t.SizeTag)
		row := map[string]any{"key": t.Key, "picture": t.Key, "title": t.Title, "line": t.Line, "text": t.Text, "tags": all, "agents": agents, "plan": nil}
		if len(t.Rules) > 0 {
			row["rules"] = t.Rules
		}
		if p := t.Plan; p != nil {
			row["plan"] = map[string]any{"vendor": p.Vendor, "key": p.Key, "name": p.Name, "usd_month": p.UsdMonth, "load_pct": p.LoadPct}
		}
		teams = append(teams, row)
	}
	jobs := []any{}
	for _, j := range c.Jobs {
		jobs = append(jobs, map[string]any{"key": j.Key, "title": j.Title, "does": j.Does, "work_from": j.WorkFrom, "owns": j.Owns, "does_not": j.DoesNot,
			"size": j.Size, "effort": j.Effort, "tags": append([]string{}, j.Tags...), "schedules": schedules(j.Schedule), "role": j.Role})
	}
	return map[string]any{"tags": tags, "teams": teams, "jobs": jobs}, nil
}
