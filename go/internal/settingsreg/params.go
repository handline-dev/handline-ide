package settingsreg

import (
	"errors"
	"fmt"

	"github.com/handline/handline/go/protocol/rpc"
)

// ParamError is a call's param that names no scope: its field and why.
type ParamError struct{ Field, Why string }

func (e *ParamError) Error() string { return e.Why }

// ScopeParam is the one of the params agent, workspace, device, account and person names, with its name; the cluster for none. A device's
// name may be empty: this machine.
func ScopeParam(params map[string]any) (scope, name string, err error) {
	scope = Cluster
	for _, s := range []string{Agent, Workspace, Device, Account, Person} {
		v, has := params[s]
		if !has || v == nil {
			continue
		}
		n, ok := v.(string)
		if !ok || (n == "" && s != Device) {
			return "", "", &ParamError{s, fmt.Sprintf("%s is a name", s)}
		}
		if scope != Cluster {
			return "", "", &ParamError{s, "name one of agent, workspace, device, account and person, or none for the cluster"}
		}
		scope, name = s, n
	}
	return scope, name, nil
}

// CallError is a ParamError or NotFound as the call's error; any other error as it is.
func CallError(err error) error {
	var bad *ParamError
	if errors.As(err, &bad) {
		return rpc.BadRequestError(bad.Why, bad.Field, rpc.InvalidParams)
	}
	var nf *NotFound
	if errors.As(err, &nf) {
		e := rpc.NotFoundError(nf.Error())
		e.Data = map[string]any{"what": nf.What, "name": nf.Name}
		return e
	}
	return err
}
