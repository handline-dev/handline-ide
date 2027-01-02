package reads

import "github.com/handline/handline/go/internal/accountsrv"

// signInWarnings is the one warning of the main computer's refused Handline sign-in, which stays while it is being signed in again.
func (e *Env) signInWarnings() []founderWarning {
	at := accountsrv.GrantStanding(e.Home)
	if at.Reason == "" {
		return nil
	}
	title := "Handline sign-in ended"
	if at.Reason == accountsrv.Suspended {
		title = "Handline account suspended"
	}
	view := map[string]any{"kind": "signin", "reason": string(at.Reason)}
	if at.Email != "" {
		view["email"] = at.Email
	}
	return []founderWarning{{id: "signin", title: title, since: ts(at.Since), view: view}}
}
