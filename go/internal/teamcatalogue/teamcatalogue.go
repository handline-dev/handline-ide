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

var markers = sync.OnceValue(func() []templates.Marker {
	m, err := templates.LoadMarkers(templates.Files, Shipped().Tags)
	if err != nil {
		panic("team template markers: " + err.Error())
	}
	return m
})

// Markers are the shipped files that say what a folder makes (team.suggest); checked at start like the catalogue.
func Markers() []templates.Marker { return markers() }
