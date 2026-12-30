package nodes

import "github.com/handline/handline/go/data/config"

// Share is what a machine shares in force: with nobody, or the whole team. Person is whose machine it is.
type Share struct {
	Mode   string // config.ShareOff or config.ShareTeam
	Person string
}

// Allows is whether the machine is shared with person: its own person always, anyone under ShareTeam.
func (s Share) Allows(person string) bool {
	return person == s.Person || s.Mode == config.ShareTeam
}
