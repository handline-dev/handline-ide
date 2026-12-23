package daemon

import (
	"crypto/tls"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
)

// The app's back-dial for a page's socket takes a live paired device's token and an id a page waits on; a runner's dial for its
// agent's page takes a runner's.
func TestWebTabBackDialIsRefusedWithAStatusAndAReason(t *testing.T) {
	t.Parallel()
	d, _ := startPort(t)
	token, _ := pair(t, d, "air")
	for _, c := range []struct {
		token, origin, query string
		status               int
		says                 string
	}{
		{"", "", "back=nope", 401, "no live paired device's token"},
		{token, "https://evil.example", "back=nope", 403, "another origin"},
		{token, "", "back=nope", 404, "no page waits for this back-dial"},
		{token, "", "page=" + strings.Repeat("0a", 32), 404, "no such page"}, // a runner's dial, from a device that lends no machine
	} {
		h := http.Header{}
		if c.token != "" {
			h.Set("Authorization", "Bearer "+c.token)
		}
		if c.origin != "" {
			h.Set("Origin", c.origin)
		}
		dialer := websocket.Dialer{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}
		ws, resp, err := dialer.Dial(fmt.Sprintf("wss://%s/webtab?%s", networkAddr(d), c.query), h)
		if ws != nil {
			ws.Close()
		}
		if err == nil || resp == nil {
			t.Fatalf("%+v: dialed", c)
		}
		b, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != c.status || !strings.Contains(string(b), c.says) {
			t.Errorf("%+v: %d %q", c, resp.StatusCode, b)
		}
	}
}
