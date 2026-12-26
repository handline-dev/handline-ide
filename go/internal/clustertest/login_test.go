package clustertest

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/joined"
)

// A login asked of the master for a runner runs there: the master answers the runner's login URL, the accounts topic's login names the
// runner, and a cancel ends it there (HANDLINE_LIVE=1, with claude installed: nothing is logged in).
func TestLiveALoginOnARunnerRunsThereAndTheMasterGetsItsURL(t *testing.T) {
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
	url, _ := got["url"].(string)
	if got["state"] != "waiting" || !strings.HasPrefix(url, "https://") {
		t.Fatalf("%v", got)
	}
	t.Logf("the runner's login gave the master a URL on %s", strings.SplitN(strings.TrimPrefix(url, "https://"), "/", 2)[0])
	login := func() map[string]any {
		list, err := c.Master.Call("accounts.list", map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		rows, _ := list["accounts"].([]any)
		for _, x := range rows {
			if a, _ := x.(map[string]any); a["name"] == "probe" {
				l, _ := a["login"].(map[string]any)
				return l
			}
		}
		return nil
	}
	if l := login(); l["machine"] != node || l["state"] != "waiting" {
		t.Fatalf("the accounts topic's login: %v", l)
	}
	if _, err := c.Master.Call("action.cancel", map[string]any{"id": got["action"].(map[string]any)["id"], "request_id": "lv-cancel"}); err != nil {
		t.Fatal(err)
	}
	if l := login(); l["state"] != "cancelled" {
		t.Fatalf("after the cancel: %v", l)
	}
}
