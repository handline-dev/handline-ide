package main

import (
	"fmt"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
)

// deviceList is `hl device list`: a line a device with whether it is the main computer, whether it is connected and since when it
// was, and the agents whose session is on it. An agent the daemon records on another device than its session's is named on both.
func deviceList(c *hlclient.Client) int {
	got, err := c.Call("node.status", nil)
	if err != nil {
		return readFailed(err, "the devices")
	}
	listed, err := c.Call("agents.list", obj{"status": true})
	if err != nil {
		return readFailed(err, "the agents")
	}
	nodes, names := list(got, "nodes"), map[string]string{}
	var cols []string
	for _, n := range nodes {
		names[str(n, "id")] = textsafe.Oneline(str(n, "name"))
		cols = append(cols, names[str(n, "id")])
	}
	rows := list(listed, "agents")
	called := agentNames(c, rows)
	width, now := nameCol(cols), time.Now().Unix()
	var out []string
	for _, n := range nodes {
		id, main, link, seen := str(n, "id"), "", "not connected", "never connected"
		if n["master"] == true {
			main = "main"
		}
		if n["online"] == true {
			link = "connected"
		}
		if at := epoch(n["last_seen"]); at != 0 {
			seen = "last " + timefmt.Ago(max(0, now-at)) + " ago"
		} else if n["online"] == true {
			seen = ""
		}
		var there []string
		for i, a := range rows {
			on, rec := str(a, "session_on"), str(a, "recorded_on")
			switch {
			case on == id && rec != "":
				there = append(there, called[i]+" (recorded on "+deviceName(names, rec)+")")
			case on == id:
				there = append(there, called[i])
			case rec == id && on != "":
				there = append(there, called[i]+" (recorded here, session on "+deviceName(names, on)+")")
			case rec == id:
				there = append(there, called[i]+" (recorded here, no session open)")
			}
		}
		line := pad(names[id], width) + pad(main, 6) + pad(link, 15) + pad(seen, 18) + strings.Join(there, ", ")
		out = append(out, strings.TrimRight(line, " "))
	}
	fmt.Println(textsafe.Text(strings.Join(out, "\n")))
	return 0
}

// agentNames is what each agents.list row is called, by its place: its name, as workspace/name when another row has the name too.
func agentNames(c *hlclient.Client, rows []obj) []string {
	count := map[string]int{}
	for _, a := range rows {
		count[str(a, "name")]++
	}
	spaces := map[string]string{}
	if len(count) < len(rows) {
		if got, err := c.Call("workspaces.list", nil); err == nil {
			for _, w := range list(got, "workspaces") {
				spaces[str(w, "key")] = str(w, "name") + "/"
			}
		}
	}
	out := make([]string, len(rows))
	for i, a := range rows {
		name := str(a, "name")
		if count[name] > 1 {
			name = spaces[str(a, "workspace")] + name
		}
		out[i] = textsafe.Oneline(name)
	}
	return out
}
