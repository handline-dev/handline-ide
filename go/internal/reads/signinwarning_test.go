package reads

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/handline/handline/go/internal/accountsrv"
)

func TestARefusedSignInWarnsUntilTheKeyIsTakenAgain(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	e := testEnv(t)
	status, code := http.StatusNoContent, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(code))
	}))
	t.Cleanup(srv.Close)
	if err := accountsrv.Save(e.Home, accountsrv.Kept{Server: srv.URL, Device: "d", Key: "key", Email: "o@x", Own: true}); err != nil {
		t.Fatal(err)
	}
	client := accountsrv.Stored(e.Home, srv.URL, nil)
	for _, tc := range []struct {
		status       int
		code, reason string
		title        string
	}{
		{http.StatusNoContent, "", "", ""},
		{http.StatusForbidden, `{"error":"suspended"}`, "suspended", "Handline account suspended"},
		{http.StatusNoContent, "", "", ""},
		{http.StatusUnauthorized, `{"error":"unauthorized"}`, "ended", "Handline sign-in ended"},
	} {
		status, code = tc.status, tc.code
		_ = client.RemoveDevice("key", "other")
		warnings := e.signInWarnings()
		if tc.reason == "" {
			if len(warnings) != 0 {
				t.Fatalf("after %d: %+v", tc.status, warnings)
			}
			continue
		}
		if len(warnings) != 1 || warnings[0].title != tc.title || warnings[0].view["reason"] != tc.reason || warnings[0].view["email"] != "o@x" {
			t.Fatalf("after %d: %+v", tc.status, warnings)
		}
	}
}
