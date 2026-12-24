package main

import (
	"fmt"
	"os"
	"strconv"

	"github.com/handline/handline/go/internal/hlclient"
)

// driveVerbs are the hl screen words that read or act in an app's window: see, click, type, key and scroll. An element number
// comes from `see`; a point (--x, --y) is in the pixels of that window's last picture.
var driveVerbs = []string{"see", "click", "type", "key", "scroll"}

func driveCmd(c *hlclient.Client, args []string) (int, bool) {
	verb := args[0]
	p, ok := parse(args[1:], []string{"--app", "--window", "--why", "--element", "--x", "--y", "--text", "--key", "--direction", "--pages", "--button", "--count"},
		[]string{"--full"}, nil)
	if !ok || len(p.pos) > 1 {
		return 0, false
	}
	app, _ := p.opt("--app")
	win, _ := p.opt("--window")
	why, _ := p.opt("--why")
	if app == "" && win == "" {
		return wrongArgs("name the app: --app <name>")
	}
	if why == "" {
		return wrongArgs(`say what it is for: hl screen %s --app <name> --why "<what for>"`, verb)
	}
	params := map[string]any{"agent": hlclient.Agent(), "why": why, "ask": newRequestID()}
	if app != "" {
		params["app"] = app
	}
	for name, field := range map[string]string{"--window": "window", "--element": "element", "--count": "clickCount"} {
		if v, ok := p.opt(name); ok {
			n, err := strconv.ParseInt(v, 10, 64)
			if err != nil {
				return wrongArgs("%s is a whole number", name)
			}
			params[field] = n
		}
	}
	for name, field := range map[string]string{"--x": "x", "--y": "y", "--pages": "pages"} {
		if v, ok := p.opt(name); ok {
			n, err := strconv.ParseFloat(v, 64)
			if err != nil {
				return wrongArgs("%s is a number", name)
			}
			params[field] = n
		}
	}
	if v, ok := p.opt("--button"); ok {
		params["mouseButton"] = v
	}
	if v, ok := p.opt("--direction"); ok {
		params["direction"] = v
	}
	word := func(flag string) string {
		if v, ok := p.opt(flag); ok {
			return v
		}
		if len(p.pos) == 1 {
			return p.pos[0]
		}
		return ""
	}
	method := "screen.control"
	switch verb {
	case "see":
		method = "screen.see"
		params["full"] = p.flags["--full"]
	case "type":
		params["action"], params["text"] = verb, word("--text")
	case "key":
		params["action"], params["key"] = verb, word("--key")
	default:
		params["action"] = verb
	}
	got, err := screenShot(c, method, params)
	if err != nil {
		fmt.Fprintln(os.Stderr, "hl screen:", err)
		return 1, true
	}
	printDrive(verb, got)
	return 0, true
}

func printDrive(verb string, got map[string]any) {
	win, _ := got["window"].(map[string]any)
	fmt.Printf("window %v (%v,%v %vx%v), picture %v pixels per point\n", win["id"], win["x"], win["y"], win["width"], win["height"], got["scale"])
	if verb == "see" {
		fmt.Println(got["path"])
		fmt.Println(got["tree"])
		return
	}
	if got["suspected_noop"] == true {
		fmt.Println("suspected no-op: the window shows no change")
	}
	diff, _ := got["diff"].(map[string]any)
	for _, side := range [][2]string{{"-", "removed"}, {"+", "added"}} {
		lines, _ := diff[side[1]].([]any)
		for _, l := range lines {
			fmt.Println(side[0], l)
		}
	}
	fmt.Println(got["path"])
}
