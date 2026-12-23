package nodes

import (
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
)

// keepAuthor keeps the author a heartbeat of node carries as that of the person whose machine node is, which their seats on any
// machine commit as; none is kept for a heartbeat that has none.
func (r *Registry) keepAuthor(node string, a *runner.BeatAuthor) {
	if a == nil {
		return
	}
	person, err := team.MachinePerson(r.DB, node)
	if err != nil || person == "" {
		r.log("nodes: %s: whose machine it is cannot be read, so its commit author is not kept: %v", r.nodeName(node), err)
		return
	}
	if _, err := db.SetPersonAuthor(r.DB, person, a.Name, a.Email, r.Now().Unix()); err != nil {
		r.log("nodes: the commit author of %s cannot be kept: %v", person, err)
	}
}
