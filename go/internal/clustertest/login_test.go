package clustertest

import (
	"encoding/base64"
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/joined"
)

// A login asked of the master for a runner opens the vendor's own login in a window on the runner, which the master reads through the
// runner's link as any of its terminals and the person types into it; a cancel closes it there (HANDLINE_LIVE=1, with claude installed: nothing is logged in).
func TestLiveALoginOnARunnerOpensItsWindowThereAndTheMasterReadsIt(t *testing.T) {
	if os.Getenv("HANDLINE_LIVE") != "1" {
		t.Skip("HANDLINE_LIVE=1 runs it")
	}
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude is not installed")
	}
	t.Parallel()
	c := Start(t, Opts{})
	node := joined.NodeIDOf(c.Runners[0].Home)
	waitFor(t, "runner online", func() bool { r := row(c.Master, node); return r != nil && r["online"] == true })
	if _, err := c.Master.Call("account.add", map[string]any{"account": "probe", "request_id": "lv-add"}); err != nil {
		t.Fatal(err)
	}
	got, err := c.Master.Call("account.login", map[string]any{"account": "probe", "machine": node, "request_id": "lv-login"})
	if err != nil {
		t.Fatal(err)
	}
	handle, _ := got["terminal"].(string)
	if got["state"] != "waiting" || !strings.HasPrefix(handle, node+":%") {
		t.Fatalf("%v", got)
	}
	var screen string
	waitFor(t, "the login window's screen", func() bool {
		h, err := c.Master.Call("terminal.attach", map[string]any{"terminal": handle})
		screen = strings.TrimSpace(strings.Join(lines(h), "\n"))
		return err == nil && screen != ""
	})
	t.Logf("the runner's login window, read on the master:\n%s", screen)
	// the person types into it as into a shell: an arrow key moves the vendor's own menu
	if got, err := c.Master.Call("terminal.input", map[string]any{"terminal": handle, "data": base64.StdEncoding.EncodeToString([]byte("\x1b[B")),
		"request_id": "lv-input"}); err != nil || got["accepted"] != true {
		t.Fatalf("typing into the login window: %v %v", got, err)
	}
	if _, err := c.Master.Call("account.login_cancel", map[string]any{"login_id": got["login_id"], "request_id": "lv-cancel"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the window closed", func() bool {
		_, err := c.Master.Call("terminal.history", map[string]any{"terminal": handle, "limit": 1, "before": 1 << 40})
		return err != nil && strings.Contains(err.Error(), "no terminal "+handle)
	})
}

// lines is the screen's text in a terminal.attach answer.
func lines(h map[string]any) []string {
	var out []string
	rows, _ := h["lines"].([]any)
	for _, l := range rows {
		m, _ := l.(map[string]any)
		s, _ := m["text"].(string)
		out = append(out, s)
	}
	return out
}
