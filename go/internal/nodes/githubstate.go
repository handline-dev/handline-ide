package nodes

import (
	"context"
	"errors"
	"maps"
	"slices"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/githubconn"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/runner"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/rpc"
)

type githubDrop struct {
	person  string
	through int64
}
type githubEffects struct {
	changed   bool
	connected []string
	drops     []githubDrop
}

func (r *Registry) keepBeatState(c *rpc.Conn, node string, beat runner.Beat, now time.Time) error {
	var addr, fp, signer *string
	if beat.Door != nil {
		addr, fp, signer = &beat.Door.Addr, &beat.Door.FP, &beat.Door.Signer
	}
	var effects githubEffects
	err := r.onCurrentLink(c, node, func(q db.Q) error {
		if err := db.KeepNodeBeat(q, node, now.Unix(), addr, fp, signer); err != nil {
			return err
		}
		if err := recordRunnerLeftovers(q, node, beat.Running, now); err != nil {
			return err
		}
		var err error
		effects, err = r.keepGitHub(q, node, beat, now.Unix())
		return err
	})
	if err == nil {
		r.afterGitHub(node, effects, c.Root())
	}
	return err
}

// ReportOwnGitHub applies this machine's folder report through the same writer as a runner's.
func (r *Registry) ReportOwnGitHub(beat runner.Beat) error {
	tx, err := r.DB.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	effects, err := r.keepGitHub(tx, r.Self, beat, r.Now().Unix())
	if err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	r.afterGitHub(r.Self, effects, nil)
	return nil
}

// keepGitHub applies a complete ordered report inside the current link's transaction.
func (r *Registry) keepGitHub(q db.Q, node string, beat runner.Beat, at int64) (githubEffects, error) {
	var effects githubEffects
	rows, err := githubconn.OnNode(q, node)
	if err != nil {
		return effects, err
	}
	people := map[string]runner.BeatGitHub{}
	for _, row := range rows {
		people[row.Person] = runner.BeatGitHub{Person: row.Person}
	}
	for _, connection := range beat.GitHub {
		if kind, _, ok := actor.Parse(connection.Person); ok && kind == actor.Person {
			people[connection.Person] = connection
		}
	}
	unread := map[string]bool{}
	for _, person := range beat.GitHubUnread {
		unread[person] = true
	}
	for _, person := range slices.Sorted(maps.Keys(people)) {
		before, err := githubconn.Get(q, person, node)
		if err != nil {
			return effects, err
		}
		connection := people[person]
		present := connection.ID != 0
		event := githubconn.Event{Kind: githubconn.Report, At: at, Present: present,
			Unread: unread[person] || (unread["*"] && !present), Who: connection.Who, Check: connection.Check, Legacy: beat.Wire < runner.WireGitHubConnections}
		result, err := githubconn.ApplyTo(q, person, node, event)
		if err != nil {
			return effects, err
		}
		if err := r.removeGitHubPerson(q, person, node, &result); err != nil {
			return effects, err
		}
		if result.Row != before {
			effects.changed = true
		}
		if result.Row.Conn != before.Conn && result.Row.State == githubconn.Connected {
			effects.connected = append(effects.connected, person)
		}
		if result.Drop {
			effects.drops = append(effects.drops, githubDrop{person: person, through: result.Through})
		}
	}
	return effects, nil
}

func (r *Registry) removeGitHubPerson(q db.Q, person, node string, result *githubconn.Result) error {
	_, id, ok := actor.Parse(person)
	if !ok {
		return nil
	}
	people, ok := q.(team.PeopleQ)
	if !ok {
		return errors.New("the GitHub report cannot read people")
	}
	removed, err := team.Removed(people, id)
	if err != nil && !errors.Is(err, team.ErrNoPerson) {
		return err
	}
	if !removed || result.Row.State == githubconn.Disconnecting {
		return nil
	}
	if result.Row.State != githubconn.Connected && result.Row.State != githubconn.Refused && result.Row.Attempt == "" {
		return nil
	}
	*result, err = githubconn.ApplyTo(q, person, node, githubconn.Event{Kind: githubconn.Disconnect})
	return err
}

func (r *Registry) afterGitHub(node string, effects githubEffects, link *rpc.Conn) {
	if effects.changed && r.GitHubChanged != nil {
		r.GitHubChanged()
	}
	for _, person := range effects.connected {
		if r.GitHubConnected != nil {
			r.GitHubConnected(person, node)
		}
	}
	for _, drop := range effects.drops {
		r.dropGitHub(node, drop, link)
	}
}

// DropGitHub asks a device to settle a previously recorded disconnect.
func (r *Registry) DropGitHub(node, person string, through int64) {
	r.dropGitHub(node, githubDrop{person: person, through: through}, nil)
}

func (r *Registry) dropGitHub(node string, drop githubDrop, link *rpc.Conn) {
	key := node + "/" + drop.person
	r.mu.Lock()
	if r.dropping == nil {
		r.dropping = map[string]bool{}
	}
	if r.dropping[key] {
		r.mu.Unlock()
		return
	}
	r.dropping[key] = true
	r.mu.Unlock()
	go func() {
		defer func() { r.mu.Lock(); delete(r.dropping, key); r.mu.Unlock() }()
		var err error
		if node == r.Self && r.GitHubDropLocal != nil {
			err = r.GitHubDropLocal(drop.person, drop.through)
		} else if link != nil {
			_, err = link.Call("runner.github.drop", map[string]any{"person": drop.person, "through": drop.through}, 30*time.Second)
		} else {
			_, err = r.Call(node, "runner.github.drop", map[string]any{"person": drop.person, "through": drop.through})
		}
		message := ""
		if err != nil {
			message = err.Error()
		}
		r.mu.Lock()
		if r.dropErrors == nil {
			r.dropErrors = map[string]string{}
		}
		previous := r.dropErrors[key]
		if message == "" {
			delete(r.dropErrors, key)
		} else {
			r.dropErrors[key] = message
		}
		r.mu.Unlock()
		if err != nil && message != previous {
			r.log("nodes: %s could not drop %s's GitHub connection: %v", r.nodeName(node), drop.person, err)
		}
	}()
}
