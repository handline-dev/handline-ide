package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/accountsrv/accounttest"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
)

const appTeamFixture = "54d1776b-335d-426a-a9f5-55aecc0b1ed6"

func TestAppAccountKeepsOneDeviceAcrossRetries(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	mux := http.NewServeMux()
	var mu sync.Mutex
	var publicKey string
	registrations := 0
	count := func() int {
		mu.Lock()
		defer mu.Unlock()
		return registrations
	}
	const account = `{"id":"acct_fixture","email":"member@example.com","provider":"github"}`
	const clusters = `[{"id":"81bdb2c6-6953-4101-8e31-95ef44c0f73c","owner":true,"person":null},` +
		`{"id":"` + appTeamFixture + `","owner":false,"person":"p2"}]`
	mux.HandleFunc("POST /v1/signin/token", func(w http.ResponseWriter, r *http.Request) {
		var request map[string]any
		_ = json.NewDecoder(r.Body).Decode(&request)
		if len(request) != 3 || request["app"] != true || request["code"] != "code" || request["code_verifier"] != "verifier" {
			t.Errorf("unexpected token request: %v", request)
		}
		_, _ = w.Write([]byte(`{"account":` + account + `,"clusters":` + clusters + `,"account_key":"hla_fixture"}`))
	})
	mux.HandleFunc("GET /v1/account", func(w http.ResponseWriter, r *http.Request) {
		assertAppKey(t, r)
		_, _ = w.Write([]byte(`{"account":` + account + `,"clusters":` + clusters + `}`))
	})
	mux.HandleFunc("DELETE /v1/account/key", func(w http.ResponseWriter, r *http.Request) {
		assertAppKey(t, r)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /v1/clusters/"+appTeamFixture+"/devices", func(w http.ResponseWriter, r *http.Request) {
		assertAppKey(t, r)
		var request map[string]string
		_ = json.NewDecoder(r.Body).Decode(&request)
		mu.Lock()
		defer mu.Unlock()
		registrations++
		if request["kind"] != "desktop" || request["enc_pub"] == "" {
			t.Errorf("unexpected registration: %v", request)
		}
		if registrations == 1 {
			publicKey = request["enc_pub"]
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		if request["enc_pub"] != publicKey {
			t.Error("registration retry changed its device key")
		}
		_, _ = w.Write([]byte(`{"account":` + account + `,"cluster":"` + appTeamFixture +
			`","device":{"id":"dev_fixture","key":"hld_fixture","owner":false,"person":"p2"}}`))
	})
	mux.HandleFunc("GET /v1/devices", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer hld_fixture" {
			t.Error("device request did not use the device key")
		}
		_, _ = w.Write([]byte(`{"devices":[{"id":"dev_fixture","person":"p2","kind":"desktop","owner":false}]}`))
	})
	server := httptest.NewServer(mux)
	defer server.Close()

	call := appAccountCaller(t, home)
	if got := call(`{"action":"session"}`); got["ok"] != true || got["account"] != nil {
		t.Fatalf("before signing in: %v", got)
	}
	if got := call(`{"action":"signIn","server":"` + server.URL + `","code":"code","verifier":"verifier"}`); got["ok"] != true || count() != 0 {
		t.Fatalf("sign-in registered a device or failed: %v", got)
	}
	if got := call(`{"action":"open","id":"11111111-1111-1111-1111-111111111111"}`); got["code"] != "no_team" || count() != 0 {
		t.Fatalf("an unknown team: %v", got)
	}
	if got := call(`{"action":"open"}`); got["code"] != "unavailable" {
		t.Fatalf("temporarily unavailable registration: %v", got)
	}
	if got := call(`{"action":"open","id":"` + appTeamFixture + `"}`); got["status"] != "offline" || got["id"] != appTeamFixture[:8] {
		t.Fatalf("offline team: %v", got)
	}
	engine := hlclient.AppEngineHome(home, appTeamFixture)
	if grant, ok := accountsrv.Load(engine); !ok || grant.Device != "dev_fixture" {
		t.Fatal("offline join lost its device grant")
	}
	if got := call(`{"action":"open"}`); got["status"] != "offline" || count() != 2 {
		t.Fatalf("retry while offline registered another device: %v", got)
	}
	if err := joined.Keep(engine, joined.Master{Token: "joined-fixture", Device: "dev-fixture"}); err != nil {
		t.Fatal(err)
	}
	if got := call(`{"action":"open"}`); got["status"] != "ready" || count() != 2 {
		t.Fatalf("opening the joined team registered again: %v", got)
	}
	if got := call(`{"action":"signOut"}`); got["ok"] != true {
		t.Fatalf("sign-out: %v", got)
	}
	if got := call(`{"action":"session"}`); got["ok"] != true || got["account"] != nil {
		t.Fatalf("after signing out: %v", got)
	}
	if _, ok := joined.Of(engine); !ok {
		t.Fatal("sign-out dropped the joined team")
	}
}

func appAccountCaller(t *testing.T, home string) func(string) map[string]any {
	return func(body string) map[string]any {
		t.Helper()
		var output bytes.Buffer
		if code := appAccount(home, strings.NewReader(body), &output); code != 0 {
			t.Fatalf("app account command exit: %d", code)
		}
		if strings.Contains(output.String(), "hla_fixture") || strings.Contains(output.String(), "hld_fixture") {
			t.Fatal("a key was exposed to the app")
		}
		var decoded map[string]any
		if err := json.Unmarshal(output.Bytes(), &decoded); err != nil {
			t.Fatal(err)
		}
		return decoded
	}
}

func assertAppKey(t *testing.T, r *http.Request) {
	t.Helper()
	if r.Header.Get("Authorization") != "Bearer hla_fixture" {
		t.Error("account request did not use the account key")
	}
}

// The shell reads the commit author with the session and sets or clears the typed one through the same command.
func TestAppAccountSetsAndClearsTheCommitAuthor(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	srv := accounttest.Start()
	defer srv.Close()
	if err := accountsrv.SaveAppKey(home, accountsrv.AppKey{Server: srv.URL, Key: accounttest.AppKey("")}); err != nil {
		t.Fatal(err)
	}
	author := func(req appAccountRequest) (typed any, def any) {
		t.Helper()
		answer := runAppAccount(home, req)
		visible, _ := answer["account"].(map[string]any)
		if answer["ok"] != true || visible == nil {
			t.Fatalf("%+v: %v", req, answer)
		}
		b, _ := json.Marshal(visible["author"])
		var typedOut any
		_ = json.Unmarshal(b, &typedOut)
		b, _ = json.Marshal(visible["defaultAuthor"])
		var defOut any
		_ = json.Unmarshal(b, &defOut)
		return typedOut, defOut
	}
	if typed, def := author(appAccountRequest{Action: "session"}); typed != nil || def.(map[string]any)["email"] != "owner@example.com" {
		t.Fatalf("session: %v %v", typed, def)
	}
	if typed, _ := author(appAccountRequest{Action: "setAuthor", Name: " Sam ", Email: "sam@example.org"}); typed.(map[string]any)["name"] != "Sam" {
		t.Fatalf("set: %v", typed)
	}
	if typed, _ := author(appAccountRequest{Action: "clearAuthor"}); typed != nil {
		t.Fatalf("clear: %v", typed)
	}
}

func TestAppHandoffLookAnswersTheInviterWhenTheServerNamesOne(t *testing.T) {
	for _, tc := range []struct{ served, inviter string }{
		{`{"email":"m@example.com","provider":"github","role":"member","inviter":"Kim"}`, "Kim"},
		{`{"email":"m@example.com","provider":"github","role":"member"}`, ""},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(tc.served)) }))
		answer := appHandoffLook(appAccountRequest{Server: server.URL, Handoff: "code", ID: appTeamFixture})
		server.Close()
		handoff, _ := answer["handoff"].(map[string]any)
		if answer["ok"] != true || handoff["team"] != nil || handoff["role"] != "member" {
			t.Fatalf("answer %v", answer)
		}
		got, present := handoff["inviter"]
		if tc.inviter == "" && present || tc.inviter != "" && got != tc.inviter {
			t.Fatalf("inviter %v (present %v), want %q", got, present, tc.inviter)
		}
	}
}
