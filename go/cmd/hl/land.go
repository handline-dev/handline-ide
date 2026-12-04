package main

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/scheduler/session"
)

// landCmd is hl land check [<commit>]: a workspace's land_check, run by the land guard in the folder of the push. It asks the daemon
// whether the commit (the one the push sends, else HEAD) lands only screen work an OK was given for, and fails when it does not or cannot be asked.
func landCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 || args[0] != "check" || len(args) > 2 || !plain(args[1:]) {
		return 0, false
	}
	agent := c.CurrentAgent()
	if agent == "" {
		fmt.Fprintln(os.Stderr, "hl land check: cannot tell who is pushing: HANDLINE_AGENT is unset")
		return 1, true
	}
	rev := os.Getenv(session.PushTipEnv) // the land guard names the commit the push sends
	if rev == session.PushTipUnknown && len(args) < 2 {
		fmt.Fprintln(os.Stderr, "hl land check: the commit this push sends cannot be told (a ref in a shell variable?): push a branch or sha written out")
		return 1, true
	}
	if len(args) == 2 {
		rev = args[1]
	} else if rev == "" {
		rev = "HEAD"
	}
	out, err := exec.Command("git", "rev-parse", "--verify", "--quiet", "--end-of-options", rev+"^{commit}").Output()
	tip := strings.TrimSpace(string(out))
	if err != nil || tip == "" {
		fmt.Fprintf(os.Stderr, "hl land check: %s is not a commit here\n", rev)
		return 1, true
	}
	c.Deadline = landCheckLimit - time.Minute // the matching runs git over each stretch of the push
	got, err := c.Call("land.check", map[string]any{"agent": agent, "tip": tip})
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl land check: the daemon could not check the push: %v\n", err)
		return 1, true
	}
	why, _ := got["why"].(string)
	if ok, _ := got["ok"].(bool); !ok {
		fmt.Println(why)
		return 1, true
	}
	if why == "" {
		why = "every screen change in it has an OK"
	}
	fmt.Println(why)
	return 0, true
}
