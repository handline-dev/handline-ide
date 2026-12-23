package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/scheduler/sysres"
)

type appAccountRequest struct {
	Action, Server, Code, Verifier, ID string
	Name, Email                        string
	UseOwnHome                         bool
}

// appAccount is the Mac shell's local command. The sign-in code and verifier arrive on stdin.
func appAccount(home string, in io.Reader, out io.Writer) int {
	var req appAccountRequest
	answer := map[string]any{"ok": false, "code": "bad_request"}
	encoder := json.NewEncoder(out)
	decoder := json.NewDecoder(io.LimitReader(in, 8192))
	if !protected.InAgentSession() && decoder.Decode(&req) == nil {
		if req.Action == "openWithApproval" {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			go func() {
				var stop any
				_ = decoder.Decode(&stop) // the shell leaves stdin open until Back, quit or the answer
				cancel()
			}()
			answer = openAppAccount(ctx, home, req, func(approval hlclient.AppApproval) error {
				return encoder.Encode(map[string]any{"approval": approval})
			})
		} else {
			answer = runAppAccount(home, req)
		}
	}
	if encoder.Encode(answer) != nil {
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
	case "setAuthor", "clearAuthor":
		if !signedIn {
			return appSessionAnswer(accountsrv.AppAccount{}, nil)
		}
		client := accountsrv.New(key.Server)
		if req.Action == "clearAuthor" {
			account, err := client.ClearAuthor(key.Key)
			return appSessionAnswer(account, err)
		}
		account, err := client.SetAuthor(key.Key, accountsrv.CommitAuthor{Name: strings.TrimSpace(req.Name), Email: strings.TrimSpace(req.Email)})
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
		return openAppAccount(context.Background(), home, req, nil)
	default:
		return map[string]any{"ok": false, "code": "bad_request"}
	}
}

func openAppAccount(ctx context.Context, home string, req appAccountRequest, show func(hlclient.AppApproval) error) map[string]any {
	key, signedIn := accountsrv.LoadAppKey(home)
	if !signedIn {
		return map[string]any{"ok": false, "code": "signed_out"}
	}
	id, err := hlclient.OpenAppTeam(ctx, home, key, req.ID,
		hlclient.Joining{Kind: "mac", DeviceName: sysres.MachineName(), Machine: sysres.MachineID()}, req.UseOwnHome, show)
	if err == nil {
		return map[string]any{"ok": true, "status": "ready", "id": id}
	}
	var refused *accountsrv.Error
	var ended hlclient.AppApprovalEnded
	switch {
	case ctx.Err() != nil:
		return map[string]any{"ok": false, "code": "cancelled"}
	case errors.As(err, &ended):
		return map[string]any{"ok": false, "code": "approval_" + string(ended)}
	case errors.Is(err, hlclient.ErrMainOffline) && !errors.As(err, &refused):
		return map[string]any{"ok": true, "status": "offline", "id": id}
	default:
		return appAccountFailure(err)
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
			"clusters": account.Clusters, "github": account.Account.GitHub, "author": account.Account.Author,
			"defaultAuthor": account.Account.DefaultAuthor}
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
