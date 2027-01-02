package main

import (
	"cmp"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// githubEvery is how often hl github connect asks how the login is.
const githubEvery = 2 * time.Second

// githubCmd connects the caller's own GitHub account (`hl github connect [--machine <node id>]`), printing GitHub's device page and
// code and waiting for the login's end, or lists who is connected where (`hl github [list]`).
func githubCmd(c *hlclient.Client, args []string) (int, bool) {
	sub, rest := "list", args
	if len(args) > 0 && (args[0] == "connect" || args[0] == "list") {
		sub, rest = args[0], args[1:]
	}
	p, ok := parse(rest, []string{"--machine"}, nil, nil)
	if !ok || len(p.pos) > 0 {
		return 0, false
	}
	if sub == "list" {
		if _, given := p.opt("--machine"); given {
			return 0, false
		}
		return githubList(c, os.Stdout), true
	}
	params := map[string]any{"request_id": newRequestID()}
	if m, given := p.opt("--machine"); given {
		params["machine"] = m
	}
	return githubConnect(c, params, os.Stdout), true
}

func githubConnect(c *hlclient.Client, params map[string]any, out io.Writer) int {
	got, err := c.Call("github.connect", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "GitHub was not connected: %v\n", err)
		return 1
	}
	id, _ := got["login_id"].(string)
	fmt.Fprintf(out, "Open %v and type the code %v\n", got["url"], got["device_code"])
	for {
		list, err := c.Call("github.list", map[string]any{})
		if err != nil {
			fmt.Fprintf(os.Stderr, "how the login is could not be read: %v\n", err)
			return 1
		}
		l, _ := list["login"].(map[string]any)
		if l == nil || l["login_id"] != id {
			fmt.Fprintln(os.Stderr, "the login is no longer known: Handline restarted")
			return 1
		}
		switch l["state"] {
		case "waiting":
			time.Sleep(githubEvery)
			continue
		case "done":
			fmt.Fprintf(out, "connected as %v\n", l["account"])
			return 0
		case "failed":
			fmt.Fprintf(os.Stderr, "the GitHub login failed: %v\n", l["reason"])
		default:
			fmt.Fprintf(os.Stderr, "the GitHub login was %v\n", l["state"])
		}
		return 1
	}
}

// githubState is what hl github adds to a connection that is not plainly connected.
func githubState(state string) string {
	switch state {
	case "refused":
		return "  (sign-in ended)"
	case "disconnecting":
		return "  (disconnecting: agents there cannot push)"
	case "connecting":
		return "  (signing in)"
	}
	return ""
}

func githubList(c *hlclient.Client, out io.Writer) int {
	got, err := c.Call("github.list", map[string]any{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "the GitHub connections could not be read: %v\n", err)
		return 1
	}
	list := anyList(got["connections"])
	if len(list) == 0 {
		fmt.Fprintln(out, "no one has connected GitHub: hl github connect")
	}
	for _, x := range list {
		m, _ := x.(map[string]any)
		state, _ := m["state"].(string)
		fmt.Fprintf(out, "%v  %v  on %v%s\n", m["person"], m["login"], cmp.Or(m["machine_name"], m["machine"]), githubState(state))
	}
	return 0
}
