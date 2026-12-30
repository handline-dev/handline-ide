package nodes

import (
	"slices"

	"github.com/handline/handline/go/data/config"
)

// Share is what a machine shares in force: with nobody, the whole team, or the people named. Person is whose machine it is.
type Share struct {
	Mode   string   // config.ShareOff, config.ShareTeam or config.SharePeople
	With   []string // the person keys of SharePeople
	Person string
}

// Allows is whether the machine is shared with person: its own person always, anyone under ShareTeam, the people named under SharePeople.
func (s Share) Allows(person string) bool {
	switch {
	case person == s.Person, s.Mode == config.ShareTeam:
		return true
	}
	return s.Mode == config.SharePeople && slices.Contains(s.With, person)
}
