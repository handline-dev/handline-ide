package adminwrites

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/templates"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/cronspec"
)

// scheduleAdopt is schedule.adopt: the founder turns on one schedule that the agent's team template suggests for its job. Their click is
// the approval, so it is no proposal. A schedule the agent already has is left as it is.
func (e *Env) scheduleAdopt(_ *rpc.Conn, p map[string]any) (any, error) {
	agent, err := e.agentNamed(p, "agent")
	if err != nil {
		return nil, err
	}
	id, _ := p["suggestion"].(string)
	if id == "" {
		return nil, rpc.BadParam("suggestion is the id agents.get shows in its template's suggestions", "suggestion")
	}
	templateKey, jobKey, name, err := team.TemplateOf(e.DB, agent)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	tmpl, ok := teamcatalogue.Shipped().Team(templateKey)
	var from templates.Agent
	if ok {
		from, ok = tmpl.AgentFor(jobKey, name)
	}
	if !ok {
		return nil, refused(agent+" was not hired from a team template that is shipped now: it has no suggestions", "state")
	}
	var chosen *cronspec.Schedule
	for _, s := range from.Schedules {
		if c := (cronspec.Schedule{Cron: s.Cron, Message: s.Message}); cronspec.SID(c) == id {
			chosen = &c
		}
	}
	if chosen == nil {
		return nil, notFound("suggestion", id, "its template suggests no schedule with that id")
	}
	have, err := cronspec.Load(e.Home, agent)
	if err != nil {
		return nil, refused(fmt.Sprintf("%s's schedules cannot be read: %v", agent, err), "state")
	}
	for _, it := range have {
		if cronspec.SID(it) == id {
			return map[string]any{"agent": agent, "suggestion": id}, nil
		}
	}
	next, err := cronspec.ParseSchedules(append(have, *chosen))
	if err != nil {
		return nil, refused(err.Error(), "state")
	}
	if err := WriteSchedules(team.NewRoster(e.Home), agent, next); err != nil {
		return nil, refused(err.Error(), "state")
	}
	return map[string]any{"agent": agent, "suggestion": id}, nil
}
