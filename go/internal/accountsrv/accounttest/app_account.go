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
	reply(w, 200, map[string]any{
		"account":  profile,
		"clusters": []map[string]any{{"id": AppCluster, "owner": owner, "person": person}},
	})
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
