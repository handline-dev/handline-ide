package accounttest

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
)

const AppCluster = "54d1776b-335d-426a-a9f5-55aecc0b1ed6"

// AppKey stands for a browser sign-in redeemed by the shell. An empty person selects the owner.
func AppKey(person string) string {
	return "app-account:" + person
}

func (s *Server) appIdentity(bearer string) (account member, owner, ok bool) {
	person, valid := strings.CutPrefix(bearer, "Bearer "+AppKey(""))
	if !valid {
		return member{}, false, false
	}
	if person == "" {
		return member{Email: "owner@example.com", Provider: "google"}, true, true
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok = s.members[person]
	return account, false, ok
}

func (s *Server) appAccount(w http.ResponseWriter, r *http.Request) {
	account, owner, ok := s.appIdentity(r.Header.Get("Authorization"))
	if !ok {
		reply(w, 401, map[string]any{"error": "unauthorized"})
		return
	}
	var person any
	if !owner {
		person = account.Person
	}
	profile := map[string]any{"id": "account-" + account.Person, "email": account.Email, "provider": account.Provider}
	if account.Name != "" {
		profile["name"] = account.Name
	}
	profile["github"] = nil
	profile["default_author"] = map[string]any{"name": account.Email, "email": account.Email}
	profile["author"] = nil
	if typed, ok := s.authors.Load(r.Header.Get("Authorization")); ok {
		profile["author"] = typed
	}
	reply(w, 200, map[string]any{
		"account":  profile,
		"clusters": []map[string]any{{"id": AppCluster, "owner": owner, "person": person}},
	})
}

// setAuthor keeps (PUT) or clears (DELETE) the commit author typed for the signed-in account, and answers as GET /v1/account does.
func (s *Server) setAuthor(w http.ResponseWriter, r *http.Request) {
	bearer := r.Header.Get("Authorization")
	if _, _, ok := s.appIdentity(bearer); !ok {
		reply(w, 401, map[string]any{"error": "unauthorized"})
		return
	}
	if r.Method == http.MethodDelete {
		s.authors.Delete(bearer)
	} else {
		var author struct {
			Name  string `json:"name"`
			Email string `json:"email"`
		}
		if json.NewDecoder(r.Body).Decode(&author) != nil || author.Name == "" || !strings.Contains(author.Email, "@") {
			reply(w, 400, map[string]any{"error": "bad_request"})
			return
		}
		s.authors.Store(bearer, map[string]any{"name": author.Name, "email": author.Email})
	}
	s.appAccount(w, r)
}

func (s *Server) registerAppDevice(w http.ResponseWriter, r *http.Request) {
	account, _, ok := s.appIdentity(r.Header.Get("Authorization"))
	if !ok || r.PathValue("cluster") != AppCluster {
		reply(w, 404, map[string]any{"error": "not_found"})
		return
	}
	var request struct {
		Kind   string `json:"kind"`
		EncPub string `json:"enc_pub"`
	}
	if json.NewDecoder(r.Body).Decode(&request) != nil || request.Kind != "desktop" || request.EncPub == "" {
		reply(w, 400, map[string]any{"error": "invalid_request"})
		return
	}
	device, ok := s.AppDevice(account.Person, request.EncPub)
	if !ok {
		reply(w, 404, map[string]any{"error": "not_found"})
		return
	}
	reply(w, 200, map[string]any{
		"account": account, "cluster": AppCluster,
		"device": map[string]any{"id": device.ID, "key": device.Key, "person": device.Person, "owner": false},
	})
}

// Handoff is what a code minted by MintHandoff stands for.
type Handoff struct {
	Email, Provider, Role string
	spent                 bool
}

// MintHandoff makes a one-time invite-page code for the app sign-in of email into the cluster AppCluster, as the site does after a join.
func (s *Server) MintHandoff(email, provider, role string) string {
	raw := make([]byte, 32)
	_, _ = rand.Read(raw)
	code := hex.EncodeToString(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.handoffs == nil {
		s.handoffs = map[string]*Handoff{}
	}
	s.handoffs[code] = &Handoff{Email: email, Provider: provider, Role: role}
	return code
}

type handoffRequest struct {
	Code    string `json:"code"`
	Cluster string `json:"cluster"`
}

func (s *Server) handoffLook(w http.ResponseWriter, r *http.Request) {
	var request handoffRequest
	_ = json.NewDecoder(r.Body).Decode(&request)
	s.mu.Lock()
	h, ok := s.handoffs[request.Code]
	valid := ok && !h.spent && request.Cluster == AppCluster
	s.mu.Unlock()
	if !valid {
		reply(w, 400, map[string]any{"error": "invalid_grant"})
		return
	}
	reply(w, 200, map[string]any{"email": h.Email, "provider": h.Provider, "role": h.Role})
}

// spendHandoff answers an app token request that carries a handoff code: once, for its team.
func (s *Server) spendHandoff(w http.ResponseWriter, code, cluster string) {
	s.mu.Lock()
	h, ok := s.handoffs[code]
	valid := ok && !h.spent && cluster == AppCluster
	if valid {
		h.spent = true
	}
	s.mu.Unlock()
	if !valid {
		reply(w, 400, map[string]any{"error": "invalid_grant"})
		return
	}
	reply(w, 200, map[string]any{
		"account":     map[string]any{"id": "account-handoff", "email": h.Email, "provider": h.Provider, "github": nil, "author": nil, "default_author": map[string]any{"name": h.Email, "email": h.Email}},
		"clusters":    []map[string]any{{"id": AppCluster, "owner": false, "person": "handoff"}},
		"account_key": AppKey("handoff"),
		"joined":      AppCluster,
	})
}

// signinToken answers a sign-in token request: a spent handoff, an invite, or a plain sign-in.
func (s *Server) signinToken(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Handoff string `json:"handoff"`
		App     bool   `json:"app"`
		Cluster string `json:"cluster"`
		Device  struct {
			Kind   string `json:"kind"`
			EncPub string `json:"enc_pub"`
		} `json:"device"`
		Invite   string `json:"invite"`
		Code     string `json:"code"`
		Verifier string `json:"code_verifier"`
	}
	_ = json.NewDecoder(r.Body).Decode(&b) // a body it cannot read leaves the fields empty
	if b.App && b.Handoff != "" {
		s.spendHandoff(w, b.Handoff, b.Cluster)
		return
	}
	if b.Code != "" && b.Verifier == "" { // a loopback code is redeemed only with its PKCE verifier
		reply(w, 400, map[string]any{"error": "invalid_grant"})
		return
	}
	if b.Invite != "" {
		s.invited(w, b.Invite, b.Device.Kind, b.Device.EncPub)
		return
	}
	owner := b.Device.Kind == "desktop" // a desktop that signs in is an owner machine
	d := s.add(b.Device.Kind, owner, b.Device.EncPub)
	s.mu.Lock()
	d.Email, d.Provider = "owner@example.com", "google"
	s.mu.Unlock()
	reply(w, 200, map[string]any{"account": map[string]any{"id": "acct1", "email": d.Email, "provider": d.Provider}, "cluster": "c1",
		"device": map[string]any{"id": d.ID, "key": d.Key, "owner": d.Owner, "person": nil}})
}
