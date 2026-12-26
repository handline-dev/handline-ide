package team

import (
	"github.com/handline/handline/go/data/db"
)

// TemplateOf is the team template and job an agent (by key) was hired from, and its name; empty for an agent made by hand.
func TemplateOf(q db.Q, agent string) (template, job, name string, err error) {
	err = q.QueryRow("SELECT COALESCE(template, ''), COALESCE(job, ''), name FROM agents WHERE 'a' || id = ?", agent).Scan(&template, &job, &name)
	return
}
