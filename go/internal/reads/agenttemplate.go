package reads

import (
	"encoding/json"
	"strings"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/scheduler/cronspec"
)

// agentTemplateView is AgentView.template: the job an agent was hired for, read from the shipped catalogue now (a fixed typo reaches old
// agents), with the schedules it could run and which of them it has. nil for an agent made by hand and for one whose template or job is
// no longer shipped.
func agentTemplateView(it Ident, cfg team.Config) map[string]any {
	if it.Template == "" || it.Job == "" {
		return nil
	}
	catalogue := teamcatalogue.Shipped()
	tmpl, ok := catalogue.Team(it.Template)
	if !ok {
		return nil
	}
	job, ok := catalogue.Job(it.Job)
	if !ok {
		return nil
	}
	agent, found := tmpl.AgentFor(it.Job, it.Name)
	if !found {
		return nil
	}
	have := map[string]bool{}
	for _, s := range storedSchedules(cfg) {
		have[cronspec.SID(s)] = true
	}
	suggestions := []any{}
	for _, s := range agent.Schedules {
		sentence, _ := cronspec.Describe(s.Cron)
		suggestions = append(suggestions, map[string]any{"id": cronspec.SID(cronspec.Schedule{Cron: s.Cron, Message: s.Message}), "cron": s.Cron,
			"sentence": sentence, "message": s.Message, "on": have[cronspec.SID(cronspec.Schedule{Cron: s.Cron, Message: s.Message})]})
	}
	return map[string]any{"team": tmpl.Key, "job": job.Key, "title": job.Title, "does": agent.Does, "work_from": job.WorkFrom, "suggestions": suggestions}
}

// storedSchedules is the schedules in an agent's config as the daemon sends them: cron and message with their spaces squeezed. A value
// that cannot be read has none.
func storedSchedules(cfg team.Config) []cronspec.Schedule {
	var list []any
	switch v := cfg["schedules"].(type) {
	case string:
		if json.Unmarshal([]byte(v), &list) != nil {
			return nil
		}
	case []any:
		list = v
	}
	var out []cronspec.Schedule
	for _, it := range list {
		m, _ := it.(map[string]any)
		cron, _ := m["cron"].(string)
		message, _ := m["message"].(string)
		out = append(out, cronspec.Schedule{Cron: strings.Join(strings.Fields(cron), " "), Message: strings.Join(strings.Fields(message), " ")})
	}
	return out
}
