// Package teamcatalogue is the team template catalogue shipped with Handline, loaded once with the daemon's cron parser.
package teamcatalogue

import (
	"sync"

	"github.com/handline/handline/go/data/team/templates"
	"github.com/handline/handline/go/scheduler/cronspec"
)

var shipped = sync.OnceValue(func() *templates.Catalogue {
	c, err := templates.Load(templates.Files, cronspec.RunsPerWeek)
	if err != nil {
		panic("team templates: " + err.Error())
	}
	return c
})

// Shipped is the catalogue in the binary; a file that fails its checks stops the daemon at start, and a test refuses it first.
func Shipped() *templates.Catalogue { return shipped() }
