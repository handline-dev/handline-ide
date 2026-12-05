package db

import (
	"strconv"
	"strings"
)

// refusedPrefix keys an account that refused a model for want of usage credits: model_refused:<model>/<account>, valued with when.
// It stands until a turn of that model succeeds on the account or a person wakes the account.
const refusedPrefix = "model_refused:"

func refusedKey(model, acct string) string { return refusedPrefix + model + "/" + acct }

// RefuseModel records that acct cannot run model without usage credits, as of at; one already kept stands.
func RefuseModel(q Q, acct, model string, at int64) error {
	if _, kept, err := Meta(q, refusedKey(model, acct)); err != nil || kept {
		return err
	}
	return SetMeta(q, refusedKey(model, acct), strconv.FormatInt(at, 10))
}

// ClearRefusals drops what acct refused: of model only, or of every model for "".
func ClearRefusals(q Q, acct, model string) error {
	if model != "" {
		return ClearMeta(q, refusedKey(model, acct))
	}
	names, err := MetaNames(q, refusedPrefix)
	if err != nil {
		return err
	}
	for _, n := range names {
		if strings.HasSuffix(n, "/"+acct) {
			if err := ClearMeta(q, n); err != nil {
				return err
			}
		}
	}
	return nil
}

// AnyRefusals is whether any account refused any model: one indexed read before a pick reads the agent's model.
func AnyRefusals(q Q) (bool, error) {
	var n int
	err := q.QueryRow("SELECT COUNT(*) FROM (SELECT 1 FROM meta WHERE name >= ? AND name < ? LIMIT 1)", refusedPrefix, refusedPrefix+"\U0010FFFF").Scan(&n)
	return n > 0, err
}

// HasRefusals is whether acct refused any model.
func HasRefusals(q Q, acct string) (bool, error) {
	names, err := MetaNames(q, refusedPrefix)
	for _, n := range names {
		if strings.HasSuffix(n, "/"+acct) {
			return true, err
		}
	}
	return false, err
}

// RefusedBy is the accounts that cannot run model without usage credits.
func RefusedBy(q Q, model string) (map[string]bool, error) {
	if model == "" {
		return nil, nil
	}
	prefix := refusedPrefix + model + "/"
	names, err := MetaNames(q, prefix)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, n := range names {
		out[strings.TrimPrefix(n, prefix)] = true
	}
	return out, nil
}
