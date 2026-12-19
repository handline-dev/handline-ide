package proposalwrites

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/protocol/rpc"
)

// A secret proposal is an agent's ask for secrets it lacks (`hl propose secret`): the founder answers it with the values
// (proposal.secret_save), which are kept at the asked scope, all or none, and the proposal is approved by that answer. The proposal
// file holds only the names; a value is in no proposal, event, log or reply, and the agent is told only which names were saved.

const maxSecretNames = 20

// secretSaveMu keeps two answers to secret proposals apart: one's undo never puts back over the other's values.
var secretSaveMu sync.Mutex

// draftSecret is the secret proposal args ask for, or why there is none.
func (e *Env) draftSecret(by string, args map[string]any, why string) (*Prop, string, error) {
	if why = strings.TrimSpace(why); why == "" {
		return nil, "say why: the owner is being asked to decide, not to rubber-stamp", nil
	}
	key := paths.WhoKey(e.Home, by)
	if actor.KindOf(key) != actor.Agent {
		return nil, "an agent asks for secrets for itself: the owner keeps one in the app", nil
	}
	files := argList(args["files"])
	names := slices.Sorted(maps.Keys(setOf(append(argList(args["secrets"]), files...))))
	if len(names) == 0 || len(names) > maxSecretNames {
		return nil, fmt.Sprintf("name 1 to %d secrets", maxSecretNames), nil
	}
	for _, n := range names {
		if err := secrets.CheckName(n); err != nil {
			return nil, err.Error(), nil
		}
	}
	scope, _ := args["scope"].(string)
	if scope == "" {
		scope = secrets.Agent
	}
	if scope != secrets.Agent && scope != secrets.Workspace {
		return nil, "a secret is asked for the agent or its workspace", nil
	}
	target, err := team.SecretTarget(e.DB, key, scope)
	if err != nil {
		return nil, "", err
	} else if target == "" {
		return nil, addr.Ref(key) + " is in no workspace: ask for the secret for yourself", nil
	}
	prop, err := newProp("secret", key, by, why)
	if err != nil {
		return nil, "", err
	}
	prop.set("set.names", strings.Join(names, ","))
	if len(files) > 0 {
		prop.set("set.files", strings.Join(slices.Sorted(maps.Keys(setOf(files))), ","))
	}
	prop.set("set.scope", scope)
	prop.set("set.target", target) // where the values land (a temp's agent, or the workspace), so the card's digest covers it
	if runs, _ := args["runs_only"].(bool); runs {
		prop.set("set.runs_only", "true")
	}
	return prop, "", nil
}

// secretAsk is what a secret proposal asks: its names, the scope and whether for runs only.
func (p *Prop) secretAsk() (names []string, scope string, runs bool) {
	sets := p.sets()
	return argList(sets["names"]), sets["scope"], sets["runs_only"] == "true"
}

// secretPlace is where a secret proposal's values are kept, and when each one kept there now was set, by name; a refusal when that is
// not where the proposal says (the agent moved since).
func (e *Env) secretPlace(p *Prop) (target string, kept map[string]int64, err error) {
	_, scope, runs := p.secretAsk()
	if target, err = team.SecretTarget(e.DB, p.str("agent"), scope); err != nil {
		return "", nil, err
	}
	if target == "" || target != p.sets()["target"] {
		return "", nil, &placeRefusal{fmt.Sprintf("the %s of %s is not the one asked for now: deny it, and it asks again", scope, addr.Ref(p.str("agent")))}
	}
	kept, err = team.SecretsAt(e.Home, scope, target, runs)
	return target, kept, err
}

type placeRefusal struct{ msg string }

func (r *placeRefusal) Error() string { return r.msg }

// secretSaveMethod is proposal.secret_save: the owner's answer to a secret proposal with its values. Each value given is kept at the
// asked scope, all or none, and the proposal is approved; a name not kept there yet needs a value, and a name not asked is refused.
func (e *Env) secretSaveMethod(c *rpc.Conn, params map[string]any) (any, error) {
	prop, subject, err := e.secretAnswered(c, params)
	if err != nil {
		return nil, err
	}
	names, scope, runs := prop.secretAsk()
	given, err := secretValues(prop, names, params["values"])
	if err != nil {
		return nil, err
	}
	secretSaveMu.Lock()
	defer secretSaveMu.Unlock()
	// Read again under the lock: a second answer waiting here finds the first one's approval and writes nothing.
	if now, why := e.open(prop.id()); why != "" || (now.str("state") != "proposed" && now.str("state") != "approved") || now.subject() != subject {
		return nil, e.refusal("proposal_settled", fmt.Sprintf("proposal %s was answered or changed meanwhile", prop.id()), prop)
	}
	target, kept, err := e.secretPlace(prop)
	if r := (*placeRefusal)(nil); errors.As(err, &r) {
		return nil, rpc.Refused(r.msg, "state", "")
	} else if err != nil {
		return nil, err
	}
	var missing []string
	for _, n := range names {
		if _, has := kept[n]; !has && given[n] == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, rpc.BadRequestError("give a value for "+strings.Join(missing, ", "), "values", rpc.InvalidParams)
	}
	undo, err := secrets.New(e.Home).SetAll(scope, target, given, runs)
	if err != nil {
		return nil, err
	}
	const tellProposer = true
	done, said, err := e.decide(prop.id(), "approved", c.Caller, "", subject, nil, tellProposer)
	if err != nil || !done {
		if uerr := undo(); uerr != nil {
			e.logf("proposal %s: the values of %s could not all be put back: %v", prop.id(), strings.Join(slices.Sorted(maps.Keys(given)), ", "), uerr)
		}
		if err != nil {
			return nil, err
		}
		return nil, rpc.Refused(strings.TrimSpace(said), "", "")
	}
	return map[string]any{"accepted": true, "said": said}, nil // Unkept: no reply is kept, as it is for secret.set
}

// secretAnswered is the open secret proposal an owner's answer names, with the subject it was read at, or why it cannot be answered.
func (e *Env) secretAnswered(c *rpc.Conn, params map[string]any) (*Prop, string, error) {
	prop, err := e.proposalNamed(params)
	if err != nil {
		return nil, "", err
	}
	if owner, err := addr.IsOwner(e.DB, c.Caller.Actor()); err != nil {
		return nil, "", err
	} else if !owner {
		return nil, "", rpc.Refused("a secret is the owner's to give", "role", "")
	}
	if prop.kind() != "secret" {
		return nil, "", rpc.Refused(fmt.Sprintf("proposal %s asks for no secrets: decide it with proposal.decide", prop.id()), "state", "")
	}
	if view := e.ProposalView(prop.id()); view == nil || view["state"] != "open" {
		state := prop.str("state")
		if view != nil {
			state = fmt.Sprint(view["state"])
		}
		return nil, "", e.refusal("proposal_settled", fmt.Sprintf("proposal %s is already %s", prop.id(), state), prop)
	}
	subject, _ := params["subject"].(string)
	if subject == "" {
		return nil, "", rpc.BadRequestError("subject is the digest proposal.list showed", "subject", rpc.InvalidParams)
	}
	if subject != prop.subject() {
		return nil, "", e.refusal("proposal_changed", fmt.Sprintf("proposal %s changed after you read it: read it again", prop.id()), prop)
	}
	return prop, subject, nil
}

// secretValues is the values an answer gives, by name: each a name asked, its value text; an empty one leaves one kept as it is.
func secretValues(prop *Prop, names []string, v any) (map[string]string, error) {
	bad := func(message string) error { return rpc.BadRequestError(message, "values", rpc.InvalidParams) }
	raw, ok := v.(map[string]any)
	if !ok {
		return nil, bad("values maps each asked name to its value")
	}
	given := map[string]string{}
	for name, v := range raw {
		value, isText := v.(string)
		if !isText {
			return nil, bad(name + "'s value is text")
		}
		if !slices.Contains(names, name) {
			return nil, bad(fmt.Sprintf("%s was not asked for in proposal %s", name, prop.id()))
		}
		if value == "" {
			continue
		}
		if why := valueProblem(value); why != "" {
			return nil, bad(name + ": " + why)
		}
		given[name] = value
	}
	return given, nil
}

// secretsSaved is the apply of a secret proposal the owner answered: its values were kept by the answer, so it says which names are
// kept, and refuses when one is not there.
func (e *Env) secretsSaved(p *Prop) (bool, string, error) {
	names, scope, runs := p.secretAsk()
	_, kept, err := e.secretPlace(p)
	if r := (*placeRefusal)(nil); errors.As(err, &r) {
		return false, r.msg, nil
	} else if err != nil {
		return false, "", err
	}
	for _, n := range names {
		if _, has := kept[n]; !has {
			return false, n + " is not kept: answer it with its value", nil
		}
	}
	said := "saved: " + strings.Join(names, ", ")
	switch {
	case runs:
		said += " (for your runs only)"
	case scope == secrets.Workspace:
		said += " (for your workspace; in each session started from now on)"
	default:
		said += " (in your next session)"
	}
	return true, said, nil
}
