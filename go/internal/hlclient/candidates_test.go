package hlclient

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"math/big"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/doorsig"
)

// doorIdentity is a master's identity key and the fingerprint a pairing names it by.
func doorIdentity(t *testing.T) (*mldsa.PrivateKey, string) {
	t.Helper()
	identity, err := mldsa.GenerateKey(mldsa.MLDSA65())
	if err != nil {
		t.Fatal(err)
	}
	return identity, doorsig.Fingerprint(identity.PublicKey())
}

// tlsDoor serves /rpc over TLS with a certificate of its own, proving the identity key on /identity, and answers its fingerprint.
func tlsDoor(t *testing.T, identity *mldsa.PrivateKey) (addr, fp string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tmpl := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "door"}, NotBefore: time.Now().Add(-time.Hour),
		NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	up := websocket.Upgrader{}
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/identity" {
			if err := doorsig.Sign(identity, *r.TLS, w.Header()); err != nil {
				t.Error(err)
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		if ws, err := up.Upgrade(w, r, nil); err == nil {
			ws.Close()
		}
	}))
	srv.TLS = &tls.Config{Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}}}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	sum := sha256.Sum256(der)
	return strings.TrimPrefix(srv.URL, "https://"), hex.EncodeToString(sum[:])
}

// Of the doors a master has, the one whose certificate is the fingerprint answers: another door that is up, here another machine on
// the same network, is not taken for it, and a door that is down is passed over.
func TestADialOfEveryDoorKeepsTheOneWhoseCertificateIsThePinnedFingerprint(t *testing.T) {
	identity, signer := doorIdentity(t)
	other, _ := tlsDoor(t, identity)
	master, fp := tlsDoor(t, identity)
	gone := httptest.NewServer(http.NotFoundHandler())
	dead := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	for _, order := range [][]string{{dead, other, master}, {master, other, dead}, {other, dead, master}} {
		ws, err := DialMasterAny(order, fp, signer)
		if err != nil {
			t.Fatalf("%v: %v", order, err)
		}
		if got := ws.RemoteAddr().String(); got != master {
			t.Fatalf("%v: answered by %s, want %s", order, got, master)
		}
		ws.Close()
	}
	if _, err := DialMasterAny([]string{other, dead}, fp, signer); err == nil {
		t.Fatal("a door that is not the master was taken for it")
	}
}

// A link names its other doors with a=; one a machine could not trust without a fingerprint is left out, and the doors are the link's
// own first.
func TestALinkNamesTheOtherDoorsOfItsMaster(t *testing.T) {
	fp := strings.Repeat("ab", 32)
	l, err := ReadLink("https://studio.local:7443/#pair=ABCD&fp=" + fp + "&a=192.168.0.5%3A7443&a=10.0.0.9%3A7443&a=studio.local%3A7443")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"studio.local:7443", "192.168.0.5:7443", "10.0.0.9:7443"}; !slices.Equal(l.Doors(), want) {
		t.Fatalf("doors %v, want %v", l.Doors(), want)
	}
	l, err = ReadLink("http://studio.tail1.ts.net:7443/#pair=ABCD&a=192.168.0.5%3A7443&a=mac.tail1.ts.net%3A7443")
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"studio.tail1.ts.net:7443", "mac.tail1.ts.net:7443"}; !slices.Equal(l.Doors(), want) {
		t.Fatalf("without a fingerprint, doors %v, want %v", l.Doors(), want)
	}
}

// With no door answering and no relay to try, the error says so in one line.
func TestNoDoorAnsweringAndNoRelaySaysSo(t *testing.T) {
	gone := httptest.NewServer(http.NotFoundHandler())
	dead := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	_, err := DialMasterAny([]string{dead, dead}, "", "")
	if err == nil {
		t.Fatal("dialled a closed door")
	}
	if got := NotReachableOn(err).Error(); !strings.HasPrefix(got, NotReachable) || strings.Contains(strings.SplitN(got, " (", 2)[0], "\n") {
		t.Fatalf("said %q", got)
	}
}

// A door that answered and was refused says so itself: signing in would not fix it, also when other doors did not answer.
func TestADoorThatAnsweredKeepsItsOwnWords(t *testing.T) {
	other := httptest.NewTLSServer(http.NotFoundHandler())
	defer other.Close()
	gone := httptest.NewServer(http.NotFoundHandler())
	dead := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	_, err := DialMasterAny([]string{dead, strings.TrimPrefix(other.URL, "https://")}, strings.Repeat("ab", 32), "cd")
	if err == nil {
		t.Fatal("dialled a door with another certificate")
	}
	if got := NotReachableOn(err).Error(); strings.HasPrefix(got, NotReachable) {
		t.Fatalf("said %q", got)
	}
}
