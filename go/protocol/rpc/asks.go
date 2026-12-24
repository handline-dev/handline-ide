package rpc

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
)

// An agent's call of a write its role may not make, on a method whose spec has x-asks, is not refused: it is checked as the owner's
// call would be and handed to Server.Ask, which keeps it for the owner to decide (a proposal of kind call).

var (
	askGroup = regexp.MustCompile(`\[[^\[\]]*\]`)
	askWord  = regexp.MustCompile(`\{([^{}]*)\}`)
)

// askLabel is a method's x-asks template written out with params: each {param} is its value, and a [...] part stays only when every
// param in it is given.
func askLabel(template string, params map[string]any) string {
	fill := func(text string) (string, bool) {
		whole := true
		out := askWord.ReplaceAllStringFunc(text, func(word string) string {
			v, has := params[word[1:len(word)-1]]
			if !has || v == nil || v == "" {
				whole = false
				return ""
			}
			return askText(v)
		})
		return out, whole
	}
	shown := askGroup.ReplaceAllStringFunc(template, func(group string) string {
		if out, whole := fill(group[1 : len(group)-1]); whole {
			return out
		}
		return ""
	})
	out, _ := fill(shown)
	return strings.TrimSpace(out)
}

func askText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// maxAskWhy is the most characters of the reason an agent gives with an ask: the owner reads it on a card.
const maxAskWhy = 500

// takeWhy removes the reason an agent gives with an ask from params and returns it trimmed and cut, "" when it gave none or not text.
func takeWhy(params map[string]any) string {
	why, _ := params["why"].(string)
	delete(params, "why")
	why = strings.Join(strings.Fields(why), " ")
	if r := []rune(why); len(r) > maxAskWhy {
		why = string(r[:maxAskWhy])
	}
	return why
}

// checkAsked refuses params that the spec's method would not take at all: a name it has none of, a required one missing, a value of
// another type. What a value may be is the handler's to say, when the owner approves it.
func checkAsked(sp SpecMethod, params map[string]any) error {
	known := map[string]SpecParam{}
	for _, p := range sp.Params {
		known[p.Name] = p
	}
	for name := range params {
		if _, ok := known[name]; !ok {
			return BadParam(fmt.Sprintf("%s takes no %s", sp.Name, name), name)
		}
	}
	for _, p := range sp.Params {
		v, has := params[p.Name]
		switch {
		case !has && p.Required:
			return BadParam(fmt.Sprintf("%s needs %s", sp.Name, p.Name), p.Name)
		case !has:
			continue
		case !typeOK(p.Type, v):
			return BadParam(fmt.Sprintf("%s is not a %s", p.Name, p.Type), p.Name)
		}
	}
	return nil
}

func typeOK(goType string, v any) bool {
	switch goType {
	case "string":
		_, ok := v.(string)
		return ok
	case "bool":
		_, ok := v.(bool)
		return ok
	case "json.Number":
		_, ok := v.(json.Number)
		return ok
	case "[]any":
		_, ok := v.([]any)
		return ok
	case "map[string]any":
		_, ok := v.(map[string]any)
		return ok
	}
	return true
}

// CheckAsk sets what a method's call by an agent is judged on beyond its params' types, before it is kept for the owner: the check its
// handler would make first, so a call the owner could not approve is refused to the agent that makes it.
func (s *Server) CheckAsk(method string, check func(c *Conn, params map[string]any) error) {
	if s.askChecks == nil {
		s.askChecks = map[string]func(*Conn, map[string]any) error{}
	}
	s.askChecks[method] = check
}

// asked is m as the call of an agent that asks: its handler keeps the call for the owner. params, which the handler is given, are the
// call's without request_id, as the owner would make it with a fresh one.
func (s *Server) asked(name, label, why string, m Method) Method {
	// the reply is the ask's own, kept for a retry and with the generic event: what the method does with its own is not asked of it
	m.Unkept, m.OwnEvent, m.Refresh, m.Fresh, m.Verbatim = false, false, nil, nil, false
	m.Handler = func(c *Conn, params map[string]any) (any, error) {
		kept := make(map[string]any, len(params))
		for k, v := range params {
			if k != "request_id" {
				kept[k] = v
			}
		}
		return s.Ask(c, name, label, why, kept)
	}
	return m
}

// AskLabel is the label a method's x-asks gives a call with params, "" for a method with none.
func AskLabel(method string, params map[string]any) string {
	sp, _ := Spec(method)
	if sp.Asks == "" {
		return ""
	}
	return askLabel(sp.Asks, params)
}
