package placement

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/hold"
)

// unshared is why node's Share does not allow the person n's session runs for, none when it does: a session never opens on a machine
// that does not share with its person, whether its task got there by a move, an old placement or a Share narrowed since.
func (p *Placer) unshared(node string, n need) hold.Reason {
	if node == p.Reg.Self || p.Reg.ShareOf == nil {
		return hold.Reason{}
	}
	share, err := p.Reg.ShareOf(node)
	if err != nil {
		return hold.Reason{}
	}
	person, err := p.Reg.PersonOfAgent(n.agent)
	if err != nil || share.Allows(person) {
		return hold.Reason{}
	}
	return hold.Reason{Kind: hold.DeviceUnfit, Device: node, Cause: p.Reg.NodeName(node) + " is not shared with " + p.personName(person)}
}

// personName is the name a person goes by on the board, their key when it has none.
func (p *Placer) personName(person string) string {
	if _, id, ok := actor.Parse(person); ok {
		if name := team.PersonName(p.DB, id); name != "" {
			return name
		}
	}
	return person
}
