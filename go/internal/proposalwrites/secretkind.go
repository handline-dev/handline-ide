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
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/secrets"
	"github.com/handline/handline/go/protocol/rpc"
)

// A secret proposal is an agent's ask to change its secrets (`hl propose secret`): names to add, kept names to delete, and kept names to
// move between its sessions and runs only. The founder answers it (proposal.secret_save) with the values of the names to add, and every
// change is made at the asked scope, all or none; the proposal is approved by that answer. The proposal file holds only the names; a
// value is in no proposal, event, log or reply, and the agent is told only what was done to which names.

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
	remove, toRuns, toEnv := argList(args["remove"]), argList(args["to_runs"]), argList(args["to_env"])
	all := slices.Concat(names, remove, toRuns, toEnv)
	if len(all) == 0 || len(all) > maxSecretNames {
		return nil, fmt.Sprintf("name 1 to %d secrets", maxSecretNames), nil
	}
	seen := map[string]bool{}
	for _, n := range all {
		if err := secrets.CheckName(n); err != nil {
			return nil, err.Error(), nil
		}
		if seen[n] {
			return nil, n + " is named twice: one change per name in an ask", nil
		}
		seen[n] = true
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
	kept, err := keptModes(e.Home, scope, target)
	if err != nil {
		return nil, "", err
	}
	if why := keptProblem(kept, scope, remove, toRuns, toEnv); why != "" {
		return nil, why, nil
	}
	prop, err := newProp("secret", key, by, why)
	if err != nil {
		return nil, "", err
	}
	for _, field := range []struct {
		key   string
		names []string
	}{{"names", names}, {"remove", remove}, {"to_runs", toRuns}, {"to_env", toEnv}} {
		if len(field.names) > 0 {
			prop.set("set."+field.key, strings.Join(slices.Sorted(slices.Values(field.names)), ","))
		}
	}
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

// secretAsk is what a secret proposal asks: the names to add (kept for runs only when runs), the kept names to delete and to move to runs
// only or to the sessions, and the scope.
type secretAsk struct {
	adds, remove, toRuns, toEnv []string
	runs                        bool
	scope                       string
}

func (p *Prop) secretAsk() secretAsk {
	sets := p.sets()
	return secretAsk{adds: argList(sets["names"]), remove: argList(sets["remove"]), toRuns: argList(sets["to_runs"]), toEnv: argList(sets["to_env"]),
		runs: sets["runs_only"] == "true", scope: sets["scope"]}
}

// modes is the ask's mode changes, true for runs only.
func (a secretAsk) modes() map[string]bool {
	out := map[string]bool{}
	for _, n := range a.toRuns {
		out[n] = true
	}
	for _, n := range a.toEnv {
		out[n] = false
	}
	return out
}

// keptAt is when each secret kept at a scope and target now was set, by name, for the sessions and for runs only.
type keptAt struct{ env, runs map[string]int64 }

func keptModes(home, scope, target string) (keptAt, error) {
	env, err := team.SecretsAt(home, scope, target, secrets.ForSessions)
	if err != nil {
		return keptAt{}, err
	}
	runs, err := team.SecretsAt(home, scope, target, secrets.ForRuns)
	return keptAt{env: env, runs: runs}, err
}

// has is whether name is kept in either mode.
func (k keptAt) has(name string) bool {
	_, env := k.env[name]
	_, runs := k.runs[name]
	return env || runs
}

// keptProblem is why an ask cannot delete or move the names it names, or "": each must be kept at the scope, and one moved must not be
// in that mode alone already.
func keptProblem(k keptAt, scope string, remove, toRuns, toEnv []string) string {
	for _, n := range slices.Concat(remove, toRuns, toEnv) {
		if !k.has(n) {
			return fmt.Sprintf("%s is not kept for your %s: only a kept secret is deleted or moved", n, scope)
		}
	}
	for _, n := range toRuns {
		if _, env := k.env[n]; !env {
			return n + " is kept for runs only already"
		}
	}
	for _, n := range toEnv {
		if _, runs := k.runs[n]; !runs {
			return n + " is kept for your sessions already"
		}
	}
	return ""
}

// secretPlace is where a secret proposal's changes are made, and what is kept there now; a refusal when that is not where the proposal
// says (the agent moved since).
func (e *Env) secretPlace(p *Prop) (target string, kept keptAt, err error) {
	scope := p.secretAsk().scope
	if scope != secrets.Agent && scope != secrets.Workspace { // the file is an agent's to edit: never a cluster-wide secret
		return "", keptAt{}, &placeRefusal{fmt.Sprintf("a secret is asked for the agent or its workspace, not the %s: deny it", scope)}
	}
	if target, err = team.SecretTarget(e.DB, p.str("agent"), scope); err != nil {
		return "", keptAt{}, err
	}
	if target == "" || target != p.sets()["target"] {
		return "", keptAt{}, &placeRefusal{fmt.Sprintf("the %s of %s is not the one asked for now: deny it, and it asks again", scope, addr.Ref(p.str("agent")))}
	}
	kept, err = keptModes(e.Home, scope, target)
	return target, kept, err
}

// addsKept is the adds' kept map: the mode they are asked for.
func (a secretAsk) addsKept(k keptAt) map[string]int64 {
	if a.runs {
		return k.runs
	}
	return k.env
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
	ask := prop.secretAsk()
	given, err := secretValues(prop, ask.adds, params["values"])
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
	for _, n := range ask.adds {
		if _, has := ask.addsKept(kept)[n]; !has && given[n] == "" {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return nil, rpc.BadRequestError("give a value for "+strings.Join(missing, ", "), "values", rpc.InvalidParams)
	}
	for _, n := range slices.Concat(ask.toRuns, ask.toEnv) {
		if !kept.has(n) {
			return nil, rpc.Refused(n+" is no longer kept, so it cannot be moved: deny the ask", "state", "")
		}
	}
	undo, err := secrets.New(e.Home).Change(ask.scope, target, given, ask.runs, ask.remove, ask.modes())
	switch {
	case errors.Is(err, protected.ErrNotTheFounder):
		return nil, rpc.Refused(err.Error(), "role", "")
	case errors.Is(err, secrets.ErrBadName), errors.Is(err, secrets.ErrNotKept):
		return nil, rpc.Refused(err.Error()+": deny the ask", "state", "")
	case err != nil:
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
	ask := p.secretAsk()
	_, kept, err := e.secretPlace(p)
	if r := (*placeRefusal)(nil); errors.As(err, &r) {
		return false, r.msg, nil
	} else if err != nil {
		return false, "", err
	}
	for _, n := range ask.adds {
		if _, has := ask.addsKept(kept)[n]; !has {
			return false, n + " is not kept: answer it with its value", nil
		}
	}
	for _, n := range ask.remove {
		if kept.has(n) {
			return false, n + " is still kept: answer the ask", nil
		}
	}
	for n, toRuns := range ask.modes() {
		if _, has := map[bool]map[string]int64{true: kept.runs, false: kept.env}[toRuns][n]; !has {
			return false, n + " is not moved: answer the ask", nil
		}
	}
	return true, ask.said(), nil
}

// said is what the asking agent is told of an answered ask, by change: "saved: A (in your next session); moved to runs only: B; deleted: C".
func (a secretAsk) said() string {
	var parts []string
	if len(a.adds) > 0 {
		saved := "saved: " + strings.Join(a.adds, ", ")
		switch {
		case a.runs:
			saved += " (for your runs only)"
		case a.scope == secrets.Workspace:
			saved += " (for your workspace; in each session started from now on)"
		default:
			saved += " (in your next session)"
		}
		parts = append(parts, saved)
	}
	if len(a.toRuns) > 0 {
		parts = append(parts, "moved to runs only: "+strings.Join(a.toRuns, ", "))
	}
	if len(a.toEnv) > 0 {
		where := " (in your next session)"
		if a.scope == secrets.Workspace {
			where = " (in each session started from now on)"
		}
		parts = append(parts, "moved to your sessions: "+strings.Join(a.toEnv, ", ")+where)
	}
	if len(a.remove) > 0 {
		parts = append(parts, "deleted: "+strings.Join(a.remove, ", "))
	}
	return strings.Join(parts, "; ")
}
