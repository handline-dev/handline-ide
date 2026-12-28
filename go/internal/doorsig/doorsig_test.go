package doorsig

import (
	"crypto/mldsa"
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"
)

// get is the headers a door signed for one connection, and that connection's state at the client.
func get(t *testing.T, key *mldsa.PrivateKey) (http.Header, tls.ConnectionState, *httptest.Server) {
	t.Helper()
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := http.Header{}
		if err := Sign(key, *r.TLS, h); err != nil {
			t.Error(err)
		}
		for k, v := range h {
			w.Header()[k] = v
		}
	}))
	srv.StartTLS()
	t.Cleanup(srv.Close)
	client := srv.Client()
	client.Transport.(*http.Transport).DisableKeepAlives = true
	resp, err := client.Get(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.Header, *resp.TLS, srv
}

func TestADoorProvesItsKeyOnThisConnectionAlone(t *testing.T) {
	key, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	want := Fingerprint(key.PublicKey())
	h, state, srv := get(t, key)
	if err := Verify(state, h, want); err != nil {
		t.Fatalf("a door's own proof: %v", err)
	}
	other, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	if Verify(state, h, Fingerprint(other.PublicKey())) == nil {
		t.Fatal("a key the pairing did not name was taken")
	}
	// What a door signed for one connection proves nothing on another: a copy of its answer replayed by a machine in the middle.
	srv.Client().Transport.(*http.Transport).CloseIdleConnections()
	_, second, _ := get(t, key)
	if Verify(second, h, want) == nil {
		t.Fatal("a proof made for another connection was taken")
	}
	if Verify(state, http.Header{}, want) == nil {
		t.Fatal("a door that gave no identity was taken")
	}
}

// BenchmarkSignAndVerify is what the door's identity costs once per connection, at the door and at the client.
func BenchmarkSignAndVerify(b *testing.B) {
	key, _ := mldsa.GenerateKey(mldsa.MLDSA65())
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	srv.StartTLS()
	defer srv.Close()
	resp, err := srv.Client().Get(srv.URL)
	if err != nil {
		b.Fatal(err)
	}
	state, want := *resp.TLS, Fingerprint(key.PublicKey())
	resp.Body.Close()
	b.Run("sign", func(b *testing.B) {
		for b.Loop() {
			if err := Sign(key, state, http.Header{}); err != nil {
				b.Fatal(err)
			}
		}
	})
	h := http.Header{}
	_ = Sign(key, state, h)
	b.Run("verify", func(b *testing.B) {
		for b.Loop() {
			if err := Verify(state, h, want); err != nil {
				b.Fatal(err)
			}
		}
	})
}
