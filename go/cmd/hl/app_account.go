package main

import (
	"encoding/json"
	"errors"
	"io"
	"net"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/scheduler/sysres"
)

type appAccountRequest struct {
	Action, Server, Code, Verifier, ID string
}

// appAccount is the Mac shell's local command. The sign-in code and verifier arrive on stdin.
func appAccount(home string, in io.Reader, out io.Writer) int {
	var req appAccountRequest
	answer := map[string]any{"ok": false, "code": "bad_request"}
	if !protected.InAgentSession() && json.NewDecoder(io.LimitReader(in, 8192)).Decode(&req) == nil {
		answer = runAppAccount(home, req)
	}
	if json.NewEncoder(out).Encode(answer) != nil {
		return 1
	}
	return 0
}

func runAppAccount(home string, req appAccountRequest) map[string]any {
	key, signedIn := accountsrv.LoadAppKey(home)
	switch req.Action {
	case "session":
		if !signedIn {
			return appSessionAnswer(accountsrv.AppAccount{}, nil)
		}
		account, err := accountsrv.New(key.Server).AppAccount(key.Key)
		if accountsrv.Is(err, "unauthorized") {
			err = accountsrv.ForgetAppKey(home)
			return appSessionAnswer(accountsrv.AppAccount{}, err)
		}
		return appSessionAnswer(account, err)
	case "signIn":
		return appAccountSignIn(home, req)
	case "signOut":
		if signedIn {
			if err := accountsrv.New(key.Server).RevokeAppKey(key.Key); err != nil {
				return appAccountFailure(err)
			}
			if err := accountsrv.ForgetAppKey(home); err != nil {
				return appAccountFailure(err)
			}
		}
		return map[string]any{"ok": true}
	case "open":
		if !signedIn {
			return map[string]any{"ok": false, "code": "signed_out"}
		}
		id, err := hlclient.OpenAppTeam(home, key, req.ID,
			hlclient.Joining{Kind: "mac", DeviceName: sysres.MachineName(), Machine: sysres.MachineID()})
		if err == nil {
			return map[string]any{"ok": true, "status": "ready", "id": id}
		}
		var refused *accountsrv.Error
		if errors.Is(err, hlclient.ErrMainOffline) && !errors.As(err, &refused) {
			return map[string]any{"ok": true, "status": "offline", "id": id}
		}
		return appAccountFailure(err)
	default:
		return map[string]any{"ok": false, "code": "bad_request"}
	}
}

func appAccountSignIn(home string, req appAccountRequest) map[string]any {
	if accountsrv.Check(req.Server) != nil || req.Code == "" || req.Verifier == "" {
		return map[string]any{"ok": false, "code": "bad_request"}
	}
	account, key, err := accountsrv.New(req.Server).FinishAppSignIn(req.Code, req.Verifier)
	if err != nil {
		return appSessionAnswer(account, err)
	}
	return appSessionAnswer(account, accountsrv.SaveAppKey(home, key))
}

func appSessionAnswer(account accountsrv.AppAccount, err error) map[string]any {
	if err != nil {
		return appAccountFailure(err)
	}
	var visible any
	if account.Account.Email != "" {
		visible = map[string]any{"email": account.Account.Email, "provider": accountsrv.KnownProvider(account.Account.Provider),
			"clusters": account.Clusters}
	}
	return map[string]any{"ok": true, "account": visible}
}

func appAccountFailure(err error) map[string]any {
	var serverError *accountsrv.Error
	var networkError net.Error
	var code string
	switch {
	case accountsrv.Is(err, "suspended"):
		code = "suspended"
	case accountsrv.Is(err, "unauthorized"):
		code = "signed_out"
	case accountsrv.Is(err, "not_found") || errors.Is(err, hlclient.ErrNoAppTeam):
		code = "no_team"
	case accountsrv.Is(err, "invalid_grant"):
		code = "signin_failed"
	case errors.Is(err, hlclient.ErrApprovalRequired):
		code = "approval_required"
	case errors.Is(err, hlclient.ErrJoinAccountServer):
		code = "unavailable"
	case errors.As(err, &serverError) && serverError.Status >= 500:
		code = "unavailable"
	case errors.As(err, &networkError):
		code = "unavailable"
	default:
		code = "join_failed"
	}
	return map[string]any{"ok": false, "code": code}
}
