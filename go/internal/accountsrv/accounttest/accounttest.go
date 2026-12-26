// Package accounttest is the account server of docs/account-server.md on loopback for tests, with its relay (relaytest): a sign-in is
// approved at once, a relay token is "<device>:<role>", and nothing is checked that the tests do not need.
package accounttest

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/handline/handline/go/internal/relay/relaytest"
)

// anyDevice and ownerOnly are who may make a call: any device of the cluster, or an owner machine only.
const anyDevice, ownerOnly = false, true

// notOwner is a device that is no owner machine.
const notOwner = false

// Device is a device as the server keeps it.
type Device struct {
	ID, Kind, Key, EncPub string
	Owner                 bool
	Person                string // the invited person a sign-in with their invite bound it to
	Email, Provider       string // the account that signed it in
}

// Server is the account server and its relay.
type Server struct {
	URL   string
	Relay *relaytest.Relay
	// OwnerPagesUntil issues owner tokens with a page grant until this Unix second, when nonzero.
	OwnerPagesUntil atomic.Int64
	// authors is the commit author typed for an app sign-in, by its bearer.
	authors sync.Map
	// Fail, when it holds a func, is asked of each call: one it says true of is answered 503.
	Fail atomic.Pointer[func(*http.Request) bool]
	// RefusePush, when it holds a func, is asked of each push: the status and error code it is refused with, 0 for none.
	RefusePush atomic.Pointer[func(push map[string]any) (int, string)]
	srv        *httptest.Server

	mu       sync.Mutex
	next     int
	devices  map[string]*Device // by id
	tickets  map[string]bool
	invites  map[string]string // person invite ticket -> person key
	members  map[string]member // person key -> accepted membership
	pushes   []map[string]any
	handoffs map[string]*Handoff // invite-page code -> what it stands for
}

type member struct {
	Person   string `json:"person"`
	Email    string `json:"email"`
	Provider string `json:"provider"`
	Name     string `json:"name,omitempty"`
}

// Pushes is each push it was sent since the last call, refused ones too, as its body says it.
func (s *Server) Pushes() []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	got := s.pushes
	s.pushes = nil
	return got
}

// Start serves an account server until Close.
func Start() *Server {
	s := &Server{Relay: relaytest.New(), devices: map[string]*Device{}, tickets: map[string]bool{},
		invites: map[string]string{}, members: map[string]member{}}
	mux := http.NewServeMux()
	mux.Handle("/v1/relay", s.Relay)
	mux.HandleFunc("GET /v1/account", s.appAccount)
	mux.HandleFunc("PUT /v1/account/author", s.setAuthor)
	mux.HandleFunc("DELETE /v1/account/author", s.setAuthor)
	mux.HandleFunc("POST /v1/clusters/{cluster}/devices", s.registerAppDevice)
	mux.HandleFunc("POST /v1/signin/device", func(w http.ResponseWriter, r *http.Request) {
		reply(w, 200, map[string]any{"device_code": "dc", "user_code": "TESTCODE", "verification_uri": s.URL + "/device",
			"verification_uri_complete": s.URL + "/device?code=TESTCODE", "expires_in": 900, "interval": 1})
	})
	mux.HandleFunc("POST /v1/signin/handoff/look", s.handoffLook)
	mux.HandleFunc("POST /v1/signin/token", func(w http.ResponseWriter, r *http.Request) {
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
	})
	mux.HandleFunc("GET /v1/devices", s.auth(anyDevice, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		s.mu.Lock()
		out := []map[string]any{}
		for _, d := range s.devices {
			var person any
			if d.Person != "" {
				person = d.Person
			}
			out = append(out, map[string]any{"id": d.ID, "kind": d.Kind, "owner": d.Owner, "person": person, "enc_pub": d.EncPub,
				"email": d.Email, "provider": d.Provider})
		}
		s.mu.Unlock()
		reply(w, 200, map[string]any{"devices": out})
	}))
	mux.HandleFunc("POST /v1/devices", s.auth(ownerOnly, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		var b struct {
			Kind   string `json:"kind"`
			Owner  bool   `json:"owner"`
			EncPub string `json:"enc_pub"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b) // a body it cannot read leaves the fields empty
		d := s.add(b.Kind, b.Owner, b.EncPub)
		reply(w, 201, map[string]any{"id": d.ID, "key": d.Key})
	}))
	mux.HandleFunc("DELETE /v1/devices/{id}", s.auth(ownerOnly, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		s.mu.Lock()
		_, ok := s.devices[r.PathValue("id")]
		delete(s.devices, r.PathValue("id"))
		s.mu.Unlock()
		if !ok {
			reply(w, 404, map[string]any{"error": "not_found"})
			return
		}
		s.Relay.Revoke(r.PathValue("id"))
		w.WriteHeader(204)
	}))
	mux.HandleFunc("POST /v1/tickets", s.auth(ownerOnly, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		s.mu.Lock()
		s.next++
		t := fmt.Sprintf("tk%d", s.next)
		s.tickets[t] = true
		s.mu.Unlock()
		reply(w, 201, map[string]any{"ticket": t, "expires_at": time.Now().Add(15 * time.Minute).Unix()})
	}))
	mux.HandleFunc("POST /v1/push", s.auth(ownerOnly, s.push))
	s.people(mux)
	mux.HandleFunc("POST /v1/tickets/redeem", func(w http.ResponseWriter, r *http.Request) {
		var b struct {
			Ticket string `json:"ticket"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b) // a body it cannot read leaves the fields empty
		s.mu.Lock()
		ok := s.tickets[b.Ticket]
		delete(s.tickets, b.Ticket)
		s.next++
		n := s.next
		s.mu.Unlock()
		if !ok {
			reply(w, 400, map[string]any{"error": "invalid_ticket"})
			return
		}
		reply(w, 200, map[string]any{"cluster": "c1", "token": fmt.Sprintf("guest-%d:guest", n), "expires_at": time.Now().Add(time.Hour).Unix()})
	})
	mux.HandleFunc("POST /v1/relay-token", s.auth(anyDevice, s.relayToken))
	s.srv = httptest.NewServer(s.withFailure(mux))
	s.URL = s.srv.URL
	return s
}

func (s *Server) push(w http.ResponseWriter, r *http.Request, _ *Device) {
	var p map[string]any
	_ = json.NewDecoder(r.Body).Decode(&p) // a body it cannot read leaves the fields empty
	s.mu.Lock()
	s.pushes = append(s.pushes, p)
	s.mu.Unlock()
	if f := s.RefusePush.Load(); f != nil {
		if status, code := (*f)(p); status != 0 {
			reply(w, status, map[string]any{"error": code})
			return
		}
	}
	w.WriteHeader(204)
}

func (s *Server) relayToken(w http.ResponseWriter, r *http.Request, d *Device) {
	role := "device"
	if d.Owner {
		role = "owner"
	}
	token := d.ID + ":" + role
	expires := time.Now().Add(24 * time.Hour).Unix()
	if until := s.OwnerPagesUntil.Load(); d.Owner && until != 0 {
		payload, _ := json.Marshal(map[string]any{"device": d.ID, "role": role, "pages": true, "exp": until})
		token, expires = "v1."+base64.RawURLEncoding.EncodeToString(payload)+".test", until
	}
	reply(w, 200, map[string]any{"token": token, "expires_at": expires})
}

func (s *Server) withFailure(next http.Handler) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if f := s.Fail.Load(); f != nil && (*f)(r) {
			reply(w, 503, map[string]any{"error": "unavailable"})
			return
		}
		next.ServeHTTP(w, r)
	}
}

// people serves a cluster's people: person invites, and removing a person with their devices and invites.
func (s *Server) people(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/members", s.auth(ownerOnly, func(w http.ResponseWriter, _ *http.Request, _ *Device) {
		s.mu.Lock()
		out := make([]member, 0, len(s.members))
		for _, accepted := range s.members {
			out = append(out, accepted)
		}
		s.mu.Unlock()
		reply(w, 200, map[string]any{"members": out, "seats": len(out)})
	}))
	mux.HandleFunc("POST /v1/invites", s.auth(ownerOnly, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		var b struct {
			Person string `json:"person"`
		}
		_ = json.NewDecoder(r.Body).Decode(&b) // a body it cannot read leaves the fields empty
		s.mu.Lock()
		s.next++
		t := fmt.Sprintf("inv%d", s.next)
		s.invites[t] = b.Person
		s.mu.Unlock()
		reply(w, 201, map[string]any{"ticket": t, "expires_at": time.Now().Add(7 * 24 * time.Hour).Unix()})
	}))
	mux.HandleFunc("DELETE /v1/members/{person}", s.auth(ownerOnly, func(w http.ResponseWriter, r *http.Request, _ *Device) {
		found, devices := s.removePerson(r.PathValue("person"))
		if !found {
			reply(w, 404, map[string]any{"error": "not_found"})
			return
		}
		for _, device := range devices {
			s.Relay.Revoke(device)
		}
		w.WriteHeader(204)
	}))
	mux.HandleFunc("DELETE /v1/membership", s.auth(anyDevice, func(w http.ResponseWriter, r *http.Request, by *Device) {
		if by.Person == "" {
			reply(w, 403, map[string]any{"error": "forbidden"})
			return
		}
		s.removePerson(by.Person)
		w.WriteHeader(204)
	}))
}

// removePerson ends person's membership, devices and open invites, and
// returns the device IDs removed.
func (s *Server) removePerson(person string) (bool, []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, found := s.members[person]
	delete(s.members, person)
	var devices []string
	for id, d := range s.devices {
		if d.Person == person {
			delete(s.devices, id)
			devices = append(devices, id)
			found = true
		}
	}
	for t, p := range s.invites {
		if p == person {
			delete(s.invites, t)
			found = true
		}
	}
	return found, devices
}

// AcceptInvite simulates accepting in the browser without registering a device.
func (s *Server) AcceptInvite(ticket, email, provider, name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, ok := s.acceptInvite(ticket, email, provider, name)
	return ok
}

// AppDevice simulates account-key registration as an unpaired desktop, after accepting a membership or for the account's owner.
func (s *Server) AppDevice(person, encPub string) (Device, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	account, ok := s.members[person]
	if person != "" && !ok {
		return Device{}, false
	}
	device := s.addLocked("desktop", notOwner, encPub)
	device.Person, device.Email, device.Provider = person, account.Email, account.Provider
	return *device, true
}

func (s *Server) acceptInvite(ticket, email, provider, name string) (member, bool) {
	person, ok := s.invites[ticket]
	if !ok {
		return member{}, false
	}
	if current, accepted := s.members[person]; accepted && current.Email != email {
		return member{}, false
	}
	accepted := member{Person: person, Email: email, Provider: provider, Name: name}
	s.members[person] = accepted
	delete(s.invites, ticket)
	return accepted, true
}

// invited answers an older app's invite sign-in with a device of the invited person.
func (s *Server) invited(w http.ResponseWriter, invite, kind, encPub string) {
	s.mu.Lock()
	accepted, ok := s.acceptInvite(invite, "mina.k@example.com", "github", "")
	if !ok {
		s.mu.Unlock()
		reply(w, 400, map[string]any{"error": "invalid_invite"})
		return
	}
	d := s.addLocked(kind, notOwner, encPub)
	d.Person, d.Email, d.Provider = accepted.Person, accepted.Email, accepted.Provider
	s.mu.Unlock()
	reply(w, 200, map[string]any{"account": map[string]any{"id": "acct-" + accepted.Person, "email": accepted.Email, "provider": accepted.Provider}, "cluster": "c1",
		"device": map[string]any{"id": d.ID, "key": d.Key, "owner": false, "person": accepted.Person}})
}

// Close stops the server.
func (s *Server) Close() { s.srv.Close() }

// Devices is every device the server has.
func (s *Server) Devices() []Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Device{}
	for _, d := range s.devices {
		out = append(out, *d)
	}
	return out
}

func (s *Server) add(kind string, owner bool, encPub string) *Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.addLocked(kind, owner, encPub)
}

func (s *Server) addLocked(kind string, owner bool, encPub string) *Device {
	s.next++
	d := &Device{ID: fmt.Sprintf("d%d", s.next), Kind: kind, Owner: owner, EncPub: encPub, Key: fmt.Sprintf("hld_%d", s.next)}
	s.devices[d.ID] = d
	return d
}

func (s *Server) auth(owner bool, h func(http.ResponseWriter, *http.Request, *Device)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		s.mu.Lock()
		var by *Device
		for _, d := range s.devices {
			if d.Key == key {
				by = d
			}
		}
		s.mu.Unlock()
		switch {
		case by == nil:
			reply(w, 401, map[string]any{"error": "unauthorized"})
		case owner && !by.Owner:
			reply(w, 403, map[string]any{"error": "forbidden"})
		default:
			h(w, r, by)
		}
	}
}

func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
