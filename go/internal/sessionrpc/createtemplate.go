package sessionrpc

import (
	"slices"

	"github.com/handline/handline/go/data/team/templates"
	"github.com/handline/handline/go/internal/teamcatalogue"
	"github.com/handline/handline/go/protocol/rpc"
)

// optionalText is createText for a field that may be left out.
const optionalText = false

// fromTemplate reads agent.create's template and job, which go together, and answers them with the role and effort the job gives a hire
// that typed none: the job's role prompt is copied, so it is the agent's own from then on.
func fromTemplate(params map[string]any, role, effort string) (templateKey, jobKey, newRole, newEffort string, err error) {
	if templateKey, err = createText(params, "template", optionalText); err != nil {
		return
	}
	if jobKey, err = createText(params, "job", optionalText); err != nil {
		return
	}
	newRole, newEffort = role, effort
	if (templateKey == "") != (jobKey == "") {
		err = rpc.BadParam("template and job go together: the team template's key and the job's key", "job")
		return
	}
	if jobKey == "" {
		return
	}
	catalogue := teamcatalogue.Shipped()
	tmpl, ok := catalogue.Team(templateKey)
	if !ok {
		err = rpc.BadParam("no team template "+templateKey+": team.templates lists them", "template")
		return
	}
	if !slices.ContainsFunc(tmpl.Agents, func(a templates.Agent) bool { return a.Job == jobKey }) {
		err = rpc.BadParam("team template "+templateKey+" has no job "+jobKey, "job")
		return
	}
	job, _ := catalogue.Job(jobKey)
	if newRole == "" {
		newRole = job.Role
	}
	if newEffort == "" {
		newEffort = job.Effort
	}
	return
}
