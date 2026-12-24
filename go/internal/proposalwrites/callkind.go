package proposalwrites

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/handline/handline/go/kit/jsontext"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/protocol/rpc"
)

// A call proposal is an agent's call of a write its role may not make (a method with x-asks in the contract), kept as the call: the
// method and its params. The owner's Allow makes that call as the owner, and the agent is told how it went.

// maxCallParams is the most characters of params a call kept for the owner holds.
const maxCallParams = 4000

var callMu sync.Mutex

// askCall is rpc.Server.Ask: it keeps the agent's call (params checked against the contract already) as a call proposal, or names the one
// open for the same call.
func (e *Env) askCall(c *rpc.Conn, method, label, why string, params map[string]any) (any, error) {
	const sortKeys, ascii = true, true
	text := jsontext.Spaced(params, sortKeys, ascii)
	if textsafe.HasUnsafe(label) || textsafe.HasUnsafe(why) || len(text) > maxCallParams {
		return refuse("a call kept for the owner is plain text of at most %d characters: the owner reads it on a card", maxCallParams)
	}
	callMu.Lock() // the scan for the same call and the write of a new one are one step
	defer callMu.Unlock()
	for _, p := range e.listing() {
		if p.kind() == "call" && slices.Contains([]string{"proposed", "approved", applying}, p.str("state")) && p.str("set.method") == method && p.str("set.params") == text {
			return e.askedReply(c, p, label)
		}
	}
	prop, err := newProp("call", c.Caller.Actor(), c.Caller.Actor(), label)
	if err != nil {
		return nil, err
	}
	prop.set("set.method", method)
	prop.set("set.params", text)
	prop.set("set.label", label)
	if why != "" {
		prop.set("set.reason", why)
	}
	for k, v := range e.moveFacts(method, params) {
		prop.set(k, v)
	}
	if err := e.writeDown(c, prop); err != nil {
		return nil, err
	}
	return e.askedReply(c, prop, label)
}

// askedReply is the answer to an agent whose call waits for the owner: a success that made nothing yet, naming the proposal.
func (e *Env) askedReply(c *rpc.Conn, prop *Prop, label string) (any, error) {
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		return map[string]any{"accepted": false, "proposal": proposalNumber(prop.id()), "said": "Waiting for the owner: " + label}, nil
	})
}

// hasWho is whether the method names an agent or device by a who param, which the card's words (the agent's own) do not give back.
func hasWho(method string) bool {
	sp, _ := rpc.Spec(method)
	for _, p := range sp.Params {
		if p.Who {
			return true
		}
	}
	return false
}

// applyCall makes the call a proposal kept, as founder, whose Allow it is; a refusal of the call is the answer, and the proposal waits
// for the owner again.
func (e *Env) applyCall(prop *Prop, founder rpc.Caller) (bool, string, error) {
	if e.srv == nil {
		return false, "this daemon makes no call by a proposal", nil
	}
	method := prop.str("set.method")
	if sp, ok := rpc.Spec(method); !ok || sp.Asks == "" {
		return false, method + " is not a call the owner is asked for", nil
	}
	d := json.NewDecoder(bytes.NewReader([]byte(prop.str("set.params"))))
	d.UseNumber()
	var params map[string]any
	if err := d.Decode(&params); err != nil || params == nil {
		return false, "the call kept in the proposal cannot be read", nil
	}
	if label := rpc.AskLabel(method, params); !hasWho(method) && label != prop.str("set.label") {
		return false, "the call kept in the proposal is not the one its card says: raise it again", nil
	}
	params["request_id"] = "proposal-" + prop.id()
	res, err := e.srv.Dispatch(founder, "proposal", "", method, params)
	var re *rpc.Error
	if errors.As(err, &re) {
		return false, re.Message, nil
	}
	if err != nil {
		return false, "", err
	}
	if out, ok := res.(map[string]any); ok {
		if said, _ := out["said"].(string); said != "" {
			return true, said, nil
		}
	}
	return true, fmt.Sprintf("done: %s", prop.str("set.label")), nil
}
