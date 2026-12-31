package compose

import (
	"database/sql"
	"slices"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/timefmt"
)

func (p *taskMovePorts) pickWaiting(agent, person string) (string, error) {
	placer, ok := p.placer.(interface {
		PickForWaiting(string, string, func(string) bool) (string, error)
	})
	if !ok {
		return p.placer.PickFor(agent, person)
	}
	var checkErr error
	node, err := placer.PickForWaiting(agent, person, func(candidate string) bool {
		why, err := p.runWhy(agent, person, candidate)
		if err != nil {
			checkErr = err
			return false
		}
		return why == ""
	})
	if err != nil {
		return "", err
	}
	if node != "" {
		return node, nil
	}
	return node, checkErr
}

func (p *taskMovePorts) runWhy(agent, person, node string) (string, error) {
	vendor := p.p.LC.Launch.Ports.Vendors.AgentVendor(agent)
	if node == p.reg.Self {
		if !slices.Contains(runner.InstalledCLIs(), vendor) {
			return vendor + " not installed", nil
		}
	} else {
		beat, _, heard := p.reg.Heard(node)
		if !heard {
			return "Offline", nil
		}
		if !slices.Contains(beat.Has.CLIs, vendor) {
			return vendor + " not installed", nil
		}
	}
	accounts, err := team.AccountsOf(p.p.db, person)
	if err != nil {
		return "", err
	}
	remote := p.reg.LoggedIn()
	loggedIn, unavailable := false, ""
	var soonest int64
	for account := range accounts {
		if p.p.LC.Launch.Ports.Vendors.AccountVendor(account) != vendor {
			continue
		}
		in := slices.Contains(remote[account], node)
		if node == p.reg.Self {
			knownIn, known := (team.Accounts{Home: p.cfg.Home}).LoginState(account)
			in = known && knownIn
		}
		if !in {
			continue
		}
		loggedIn = true
		usage := p.p.LC.Launch.Ports.Usage
		verdict := p.p.LC.Launch.CanChooseForPersonOn(agent, person, localNode(p.reg.Self, node), account)
		if verdict.OK {
			return "", nil
		}
		unavailable = verdict.Why
		if !verdict.AtWall {
			continue
		}
		wall := usage.Wall(account, agent)
		if wall == nil {
			continue
		}
		until := wall.Reset
		if wall.Longer != nil && wall.Longer.Reset > until {
			until = wall.Longer.Reset
		}
		if until > 0 && (soonest == 0 || until < soonest) {
			soonest = until
		}
	}
	if !loggedIn {
		return "Not logged in", nil
	}
	if soonest > 0 {
		return "At its usage limit until " + timefmt.Stamp(soonest, timefmt.Clock), nil
	}
	if unavailable != "" {
		return unavailable, nil
	}
	return "At its usage limit", nil
}

func localNode(self, node string) string {
	if self == node {
		return ""
	}
	return node
}

func (p *taskMovePorts) Places(task int64, person string) (taskmove.Places, error) {
	loggedIn, err := p.loggedInOf(person)
	if err != nil {
		return taskmove.Places{}, err
	}
	return p.policy.ListPlaces(task, person, loggedIn)
}

// AgentPlaces is agent.places: the devices its reader may see, with their own logins.
func (p *taskMovePorts) AgentPlaces(agent, person string) (taskmove.AgentPlaces, error) {
	loggedIn, err := p.loggedInOf(person)
	if err != nil {
		return taskmove.AgentPlaces{}, err
	}
	return p.policy.ListAgentPlaces(agent, person, loggedIn)
}

// loggedInOf answers whether an account of person's for agent's tool is logged in on a machine.
func (p *taskMovePorts) loggedInOf(person string) (func(agent, person, node string) (bool, error), error) {
	accounts, err := team.AccountsOf(p.p.db, person)
	if err != nil {
		return nil, err
	}
	remote := p.reg.LoggedIn()
	own := map[string]bool{}
	for account := range accounts {
		in, known := (team.Accounts{Home: p.cfg.Home}).LoginState(account)
		own[account] = in && known
	}
	return func(agent, _ string, node string) (bool, error) {
		vendor := p.p.LC.Launch.Ports.Vendors.AgentVendor(agent)
		for account := range accounts {
			if p.p.LC.Launch.Ports.Vendors.AccountVendor(account) != vendor {
				continue
			}
			if node == p.reg.Self && own[account] || node != p.reg.Self && slices.Contains(remote[account], node) {
				return true, nil
			}
		}
		return false, nil
	}, nil
}

// knownMachine is whether node is a machine of the cluster; this one is, with a row or not yet.
func knownMachine(q *sql.DB, self string) func(string) (bool, error) {
	return func(node string) (bool, error) {
		if node == self {
			return true, nil
		}
		return team.NodeKnown(q, node)
	}
}
