package accounttest

import (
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
