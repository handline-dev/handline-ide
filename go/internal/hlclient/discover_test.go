package hlclient

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func heard(found ...Found) Browser { return func(context.Context) []Found { return found } }

// When no stored address answers, the door a browse hears with the pinned fingerprint is dialled and its address handed back to be kept.
func TestADoorHeardOnTheLANWithThePinnedFingerprintIsDialledAndKept(t *testing.T) {
	identity, signer := doorIdentity(t)
	master, fp := tlsDoor(t, identity)
	gone := httptest.NewServer(http.NotFoundHandler())
	dead := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	ws, found, err := DialMasterBrowsing(time.Second, []string{dead}, fp, signer, heard(Found{master, fp}), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	ws.Close()
	if found != master {
		t.Fatalf("kept %q, want %q", found, master)
	}
}

// A door heard with another fingerprint is not dialled, even when it answers; a stored address that answers is not browsed for.
func TestADoorHeardWithAnotherFingerprintIsIgnored(t *testing.T) {
	identity, signer := doorIdentity(t)
	master, fp := tlsDoor(t, identity)
	other, otherFP := tlsDoor(t, identity)
	gone := httptest.NewServer(http.NotFoundHandler())
	dead := strings.TrimPrefix(gone.URL, "http://")
	gone.Close()
	if _, _, err := DialMasterBrowsing(time.Second, []string{dead}, fp, signer, heard(Found{other, otherFP}), time.Second); err == nil {
		t.Fatal("a door with another fingerprint was dialled")
	}
	_, _, err := DialMasterBrowsing(time.Second, []string{dead}, fp, signer, heard(Found{other, fp}), time.Second)
	if err == nil {
		t.Fatal("a door that says the pinned fingerprint but presents another certificate was taken for the master")
	}
	if strings.HasPrefix(NotReachableOn(err).Error(), NotReachable) {
		t.Fatalf("a heard door that refused is not a network that cannot be reached: %v", err)
	}
	browsed := false
	ws, found, err := DialMasterBrowsing(time.Second, []string{master}, fp, signer, func(context.Context) []Found { browsed = true; return nil }, time.Second)
	if err != nil || found != "" || browsed {
		t.Fatalf("a stored address that answers: %v, kept %q, browsed %v", err, found, browsed)
	}
	ws.Close()
}

// With no candidate and nothing heard the error is the dial's own, which sends the caller on to the relay as before; a master with no
// pinned fingerprint is never browsed for.
func TestWithNothingHeardTheDialFailsAsBefore(t *testing.T) {
	identity, signer := doorIdentity(t)
	_, fp := tlsDoor(t, identity)
	browsed := false
	browse := func(context.Context) []Found { browsed = true; return nil }
	if _, _, err := DialMasterBrowsing(time.Second, nil, fp, signer, browse, time.Second); err == nil || !browsed {
		t.Fatalf("no candidate and nothing heard: %v, browsed %v", err, browsed)
	}
	browsed = false
	if _, _, err := DialMasterBrowsing(time.Second, nil, "", "", browse, time.Second); err == nil || browsed {
		t.Fatalf("no fingerprint: %v, browsed %v", err, browsed)
	}
}
