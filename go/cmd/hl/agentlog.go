package main

import (
	"fmt"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
)

// agentLog is `hl agent <name> --log`: what happened to one agent, a line each with its local time, oldest first.
func agentLog(c *hlclient.Client, name string, params obj) int {
	got, err := c.Call("agent.log", params)
	if err != nil {
		return readFailed(err, name)
	}
	lines := list(got, "lines")
	if len(lines) == 0 {
		fmt.Println("nothing recorded of " + textsafe.Oneline(name) + " in that span")
		return 0
	}
	if got["more"] == true {
		fmt.Println("(older lines are left out)")
	}
	for _, l := range lines {
		line := logStamp(l["at"]) + "  " + textsafe.Oneline(str(l, "text"))
		if n := num(l, "times"); n > 1 {
			line += fmt.Sprintf("   (%d times since %s)", n, logStamp(l["first"]))
		}
		fmt.Println(line)
	}
	return 0
}

// logStamp is a wire Timestamp as the local day and time.
func logStamp(ts any) string { return timefmt.Stamp(epoch(ts), timefmt.Short) }
