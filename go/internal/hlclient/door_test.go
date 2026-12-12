package hlclient

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A door that refuses a dial says its status and line; one that cannot be reached says no status.
func TestADoorsRefusalKeepsItsStatusAndLine(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "refused: the page is taken", http.StatusConflict)
	}))
	addr := strings.TrimPrefix(srv.URL, "http://")
	_, err := DialDoor(addr, "", "/webtab?page=x", nil)
	var refused *DoorRefused
	if !errors.As(err, &refused) || refused.Status != http.StatusConflict || refused.Said != "refused: the page is taken" {
		t.Fatalf("refused: %v", err)
	}
	srv.Close()
	if _, err := DialDoor(addr, "", "/webtab?page=x", nil); err == nil || errors.As(err, &refused) {
		t.Fatalf("gone: %v", err)
	}
}
