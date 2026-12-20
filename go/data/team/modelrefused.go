package team

import (
	"encoding/json"
	"os"
	"strings"
	"time"
	"unicode"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/paths"
)

// Refusal is why an account cannot run a model without usage credits.
type Refusal struct {
	// Plan is the plan that cannot run it, as a person reads it (Pro); "" when only the account's own refused turn says so.
	Plan   string
	Family string // the model's family as a person reads it (Fable)
}

// Words is the refusal after the account's name: "is on the Pro plan, which can't run Fable without usage credits".
func (r Refusal) Words() string {
	if r.Plan == "" {
		return "can't run " + r.Family + " without usage credits"
	}
	return "is on the " + r.Plan + " plan, which can't run " + r.Family + " without usage credits"
}

// Short is the refusal as a menu row's label: "Pro plan: no Fable".
func (r Refusal) Short() string {
	if r.Plan == "" {
		return "No " + r.Family + " without usage credits"
	}
	return r.Plan + " plan: no " + r.Family
}

// RefusedAccounts is the accounts that cannot run agent's model without usage credits, and why each. An account cannot when it refused
// the model itself, or when another account of the same plan did (planKey): what one account of a plan showed it cannot run, none of
// that plan runs. Derived from the refusals kept, so it ends with the refusal it comes from. On an error the accounts' own refusals
// still come back.
func RefusedAccounts(q db.Q, r *Roster, agent string) (map[string]Refusal, error) {
	if some, err := db.AnyRefusals(q); err != nil || !some {
		return nil, err
	}
	model, err := r.Model(agent)
	if err != nil || model == "" {
		return nil, err
	}
	return RefusedAccountsFor(q, r.Home, model)
}

// RefusedAccountsFor is RefusedAccounts for model, which an agent would run after a move to another tool.
func RefusedAccountsFor(q db.Q, home, model string) (map[string]Refusal, error) {
	if some, err := db.AnyRefusals(q); err != nil || !some {
		return nil, err
	}
	out, _, err := modelRefusals(q, home, model)
	return out, err
}

// modelRefusals is RefusedAccounts for model, with the plan key of each account it read (planKey).
func modelRefusals(q db.Q, home, model string) (map[string]Refusal, map[string]string, error) {
	refused, err := db.RefusedBy(q, model)
	if err != nil || len(refused) == 0 {
		return nil, nil, err
	}
	family := familyWord(model)
	out := map[string]Refusal{}
	for acct := range refused {
		out[acct] = Refusal{Family: family}
	}
	keys := map[string]string{}
	plans := map[string]bool{}
	for acct := range refused {
		k, err := planKey(q, home, acct, family)
		if err != nil {
			return out, keys, err
		}
		keys[acct] = k
		if k != "" {
			plans[k] = true
			out[acct] = Refusal{Plan: planWord(k), Family: family}
		}
	}
	if len(plans) == 0 {
		return out, keys, nil
	}
	for _, acct := range paths.ListAccounts(home) {
		if refused[acct] {
			continue
		}
		k, err := planKey(q, home, acct, family)
		if err != nil {
			return out, keys, err
		}
		keys[acct] = k
		if plans[k] {
			out[acct] = Refusal{Plan: planWord(k), Family: family}
		}
	}
	return out, keys, nil
}

// planKey is the plan acct is on, as vendor/plan/tier, when what one account of that plan cannot run says the same of it; "" when not:
// its plan is not known (only a driver that reports one names it), its usage credits are on or not known to be off, or it meters family
// with a weekly window of its own, so its plan runs that family and a refusal there was the window used up. The rate-limit tier tells
// apart plans the subscription type names alike (Max 5x and 20x).
func planKey(q db.Q, home, acct, family string) (string, error) {
	plan, _, err := db.Meta(q, "plan_seen:"+acct)
	if err != nil || plan == "" {
		return "", err
	}
	rd, ok := readCredits(home, acct)
	if !ok || rd.Extra == nil || rd.Extra.On {
		return "", nil
	}
	for _, w := range rd.Models {
		if strings.EqualFold(w.Name, family) {
			return "", nil
		}
	}
	_, tier := Accounts{Home: home}.RecordedPlan(acct)
	return AccountVendor(home, acct) + "/" + plan + "/" + tier, nil
}

// creditsMaxAgeS: a usage reading older than this names no usage credits, as the usage package judges its own (a day).
const creditsMaxAgeS = 86400

type creditsReading struct {
	At    int64 `json:"collected_at"`
	Extra *struct {
		On bool `json:"on"`
	} `json:"extra"`
	Models []struct {
		Name string `json:"name"`
	} `json:"model_windows"`
}

// readCredits is acct's last usage reading as its status file keeps it, when one recent enough is there.
func readCredits(home, acct string) (creditsReading, bool) {
	var rd creditsReading
	b, err := os.ReadFile(paths.StatusFile(home, acct))
	if err != nil || json.Unmarshal(b, &rd) != nil || time.Now().Unix()-rd.At > creditsMaxAgeS {
		return creditsReading{}, false
	}
	return rd, true
}

// planWord is a planKey's plan as a person reads it: claude/pro/ is Pro.
func planWord(key string) string {
	return upperFirst(strings.Split(key, "/")[1])
}

// familyWord is a model's family as a person reads it: claude-fable-5-2, fable and fable[1m] are Fable. Another id with a dash
// (gpt-5-codex) is itself; one that names no family is the model as it is.
func familyWord(model string) string {
	name, _, _ := strings.Cut(model, "[")
	trimmed, claude := strings.CutPrefix(name, "claude-")
	if !claude && strings.Contains(name, "-") || trimmed == "" {
		return model
	}
	for i := 1; i < len(trimmed); i++ {
		if trimmed[i-1] == '-' && unicode.IsDigit(rune(trimmed[i])) {
			trimmed = trimmed[:i-1]
			break
		}
	}
	return upperFirst(trimmed)
}

func upperFirst(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// ModelWorked forgets that agent's account cannot run its model, once a turn of it there has ended well: its own refusal, and when
// another account of its plan's refusal was what kept it off (RefusedAccounts), every refusal of that plan, which the turn disproves.
func ModelWorked(q db.Q, home, agent string) error {
	acct, err := CurrentAccount(q, agent)
	if err != nil || acct == "" {
		return err
	}
	if some, err := db.AnyRefusals(q); err != nil || !some {
		return err
	}
	model, err := NewRosterOn(q, home).Model(agent)
	if err != nil || model == "" {
		return err
	}
	refused, keys, err := modelRefusals(q, home, model)
	if err != nil {
		return err
	}
	if _, off := refused[acct]; !off {
		return nil
	}
	for other := range refused {
		if other == acct || keys[acct] != "" && keys[other] == keys[acct] {
			if err := db.ClearRefusals(q, other, model); err != nil {
				return err
			}
		}
	}
	return nil
}

// RefuseModelOf keeps that acct cannot run agent's model, from a turn of it refused there at at.
func RefuseModelOf(q db.Q, home, agent, acct string, at int64) error {
	model, err := NewRosterOn(q, home).Model(agent)
	if err != nil || model == "" {
		return err
	}
	return db.RefuseModel(q, acct, model, at)
}
