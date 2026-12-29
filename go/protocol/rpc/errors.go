// Package rpc is the daemon's JSON-RPC 2.0 connection (contract/protocol.md, "Framing", "Handshake" and
// "Errors"): one object per message, many calls on one connection, hello first, every failure a typed error.
package rpc

import (
	"errors"
	"fmt"
)

const (
	BadRequest    = -32600
	NotFound      = -32001
	RefusedCode   = -32002
	Internal      = -32603
	ParseError    = -32700
	InvalidParams = -32602
	NoSuchMethod  = -32601
)

// Error is a call that failed as the wire says it: the JSON-RPC code, the stable data.code, the rest of data.
type Error struct {
	RPCCode int
	Code    string
	Message string
	Data    map[string]any
}

func (e *Error) Error() string { return fmt.Sprintf("%s: %s", e.Code, e.Message) }

// IsUnpaired reports a permanent device refusal, including through wrappers.
func IsUnpaired(err error) bool {
	var rpcErr *Error
	return errors.As(err, &rpcErr) && rpcErr.Data["gate"] == "unpaired"
}

// Wire is the error as a JSON-RPC reply carries it, for a server that answers without an rpc.Server.
func (e *Error) Wire() map[string]any { return e.wire() }

func (e *Error) wire() map[string]any {
	data := map[string]any{"code": e.Code}
	for k, v := range e.Data {
		data[k] = v
	}
	return map[string]any{"code": e.RPCCode, "message": e.Message, "data": data}
}

// BadRequestError is a malformed call; field names the offending member when there is one.
func BadRequestError(message, field string, rpcCode int) *Error {
	e := &Error{RPCCode: rpcCode, Code: "bad_request", Message: message}
	if field != "" {
		e.Data = map[string]any{"field": field}
	}
	return e
}

// NotFoundError says what was not found.
func NotFoundError(message string) *Error {
	return &Error{RPCCode: NotFound, Code: "not_found", Message: message}
}

// IsNotFound reports a not_found error, including through wrappers.
func IsNotFound(err error) bool {
	var rpcErr *Error
	return errors.As(err, &rpcErr) && rpcErr.Code == "not_found"
}

// Refused is fail-closed: a refusal carries the reason, the gate that said no and a hint when one helps.
func Refused(reason, gate, hint string) *Error {
	d := map[string]any{"reason": reason}
	if gate != "" {
		d["gate"] = gate
	}
	if hint != "" {
		d["hint"] = hint
	}
	return &Error{RPCCode: RefusedCode, Code: "refused", Message: reason, Data: d}
}

// Settled is the end a write found already holding, or a later write made moot (contract: gate settled). By, Device and At say who
// settled it, on which device and when, where the daemon's records know it; they are left empty otherwise.
type Settled struct {
	Outcome string // the end as it holds now: approved, rejected, removed, ended, withdrawn, answered...
	Same    bool   // it is the end this call asked for
	By      string
	Device  string
	At      int64 // Unix seconds, 0 when unknown
}

// SettledRefusal is the one refusal for a write whose end already holds: gate settled, data.settled the end, the reason the whole
// sentence a screen shows as is ("Already approved on iPhone by Alex").
func SettledRefusal(s Settled) *Error {
	reason := "Already " + s.Outcome
	if s.Device != "" {
		reason += " on " + s.Device
	}
	if s.By != "" {
		reason += " by " + s.By
	}
	return settledError(reason, s)
}

// SettledGone is the settled refusal of removing what is not there: removed, the very end asked for, nobody to name.
func SettledGone(kind, name string) *Error {
	return settledError("no "+kind+" "+name+" here; nothing to remove", Settled{Outcome: "removed", Same: true})
}

func settledError(reason string, s Settled) *Error {
	e := Refused(reason, "settled", "")
	end := map[string]any{"outcome": s.Outcome, "same": s.Same, "by": nil, "device": nil, "at": nil}
	if s.By != "" {
		end["by"] = s.By
	}
	if s.Device != "" {
		end["device"] = s.Device
	}
	if s.At != 0 {
		end["at"] = s.At
	}
	e.Data["settled"] = end
	return e
}

// BadParam is a call whose parameter field is missing or wrong: a bad request with the invalid-params code.
func BadParam(message, field string) *Error {
	return BadRequestError(message, field, InvalidParams)
}
