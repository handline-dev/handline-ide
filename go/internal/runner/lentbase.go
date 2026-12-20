package runner

import (
	"strings"

	"github.com/handline/handline/go/internal/lentrun"
)

// lentAsk is what a run's caller is besides its commit: the base its repo merges into and the email it commits as, so the run here
// sees main and origin/main and judges commits as it would there.
type lentAsk struct {
	base     lentrun.Base
	identity string
}

// pushIdentity is the variable a check reads the pushing account from (tools/localrefs.py).
const pushIdentity = "HANDLINE_PUSH_IDENTITY"

// lentAskOf reads a run's base and identity; a ref or an email that is not a string, or an email over one line, is left out.
func lentAskOf(p map[string]any) lentAsk {
	a := lentAsk{base: lentrun.Base{Refs: map[string]string{}}}
	base, _ := p["base"].(map[string]any)
	refs, _ := base["refs"].(map[string]any)
	for ref, sha := range refs {
		if s, ok := sha.(string); ok {
			a.base.Refs[ref] = s
		}
	}
	a.base.OriginHead, _ = base["origin_head"].(string)
	if id, _ := p["identity"].(string); !strings.ContainsAny(id, "\n\r\x00") {
		a.identity = id
	}
	return a
}

// env is the run's environment: env, with the caller's identity when it sent one.
func (a lentAsk) env(env []string) []string {
	if a.identity == "" {
		return env
	}
	return append(env, pushIdentity+"="+a.identity)
}
