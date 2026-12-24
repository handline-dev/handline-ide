package main

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// screenCmd is hl screen: `list` the on-screen windows, `shot --app <name> [--window <id>] --why "<what for>" [--full]` one window saved
// as a PNG, at one pixel per point unless --full. The daemon does the capture, so macOS asks for screen recording for Handline and not
// for the agent's shell; an app a person has not always allowed is asked of them first, with the reason.
func screenCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	if slices.Contains(driveVerbs, args[0]) {
		return driveCmd(c, args)
	}
	p, ok := parse(args[1:], []string{"--app", "--window", "--why"}, []string{"--full"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params := map[string]any{"agent": hlclient.Agent()}
	switch args[0] {
	case "list":
		got, err := c.Call("screen.list", params)
		if err != nil {
			fmt.Fprintln(os.Stderr, "hl screen:", err)
			return 1, true
		}
		for _, w := range list(got, "windows") {
			fmt.Printf("%-7v %-24v %-32v %v\n", w["id"], w["app"], w["bundle"], w["title"])
		}
		return 0, true
	case "shot":
		app, _ := p.opt("--app")
		win, _ := p.opt("--window")
		if app == "" && win == "" {
			return wrongArgs("name the app to capture: --app <name>")
		}
		why, _ := p.opt("--why")
		if why == "" {
			return wrongArgs(`say what the capture is for: hl screen shot --app <name> --why "<what for>"`)
		}
		params["why"], params["ask"] = why, newRequestID()
		params["full"] = p.flags["--full"]
		if app != "" {
			params["app"] = app
		}
		if win != "" {
			var n int64
			if _, err := fmt.Sscan(win, &n); err != nil {
				return wrongArgs("--window is a number from hl screen list")
			}
			params["window"] = n
		}
		got, err := screenShot(c, "screen.shot", params)
		if err != nil {
			fmt.Fprintln(os.Stderr, "hl screen:", err)
			return 1, true
		}
		fmt.Println(got["path"])
		return 0, true
	}
	return 0, false
}

// screenShotWaitS bounds a capture: the daemon may wait an hour for a person's answer (prompts.HookWaitS), and a little more covers the
// capture and the reply's way back.
const screenShotWaitS = 3600 + 60

// screenShot is method (screen.shot, screen.see or screen.control), asked again under the same key of the daemon that comes back when the connection breaks before a reply (a
// restart), within the same hour, so the person's ask stays the same one.
func screenShot(c *hlclient.Client, method string, params map[string]any) (map[string]any, error) {
	end := time.Now().Add(screenShotWaitS * time.Second)
	for broke := false; ; broke = true {
		waiting := *c
		waiting.Deadline = time.Until(end)
		got, err := waiting.Call(method, params)
		var down *hlclient.DaemonDown
		retry := hlclient.BrokenOff(err) || broke && errors.As(err, &down)
		if err == nil || !retry || !daemonBack(c, end) {
			return got, err
		}
	}
}
