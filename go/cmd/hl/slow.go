package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
)

func daemonCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 || args[0] != "slow" || len(args) > 2 {
		return 0, false
	}
	want := 0
	if len(args) == 2 {
		n, ok := integer(args[1])
		if !ok {
			return 0, false
		}
		want = n
	}
	return daemonSlow(c, os.Stdout, want), true
}

// daemonSlow prints the recorded spells of slow requests, a line each, or all that was recorded of spell want.
func daemonSlow(c *hlclient.Client, out io.Writer, want int) int {
	got, err := c.Call("daemon.slow", map[string]any{})
	if err != nil {
		fmt.Fprintf(os.Stderr, "the slow spells could not be read: %v\n", err)
		return 1
	}
	spells := anyList(got["spells"])
	if len(spells) == 0 {
		fmt.Fprintln(out, "no slow spell is recorded: the setting slow_watch turns the watch on (hl settings set slow_watch true)")
	}
	for _, x := range spells {
		m, _ := x.(map[string]any)
		id := fmt.Sprint(m["id"])
		if want != 0 {
			if id != fmt.Sprint(want) {
				continue
			}
			full, err := json.MarshalIndent(m, "", "  ")
			if err != nil {
				fmt.Fprintln(os.Stderr, err)
				return 1
			}
			fmt.Fprintln(out, string(full))
			return 0
		}
		ended := "still on"
		if s, ok := m["ended_at"].(string); ok {
			ended = "to " + s
		}
		var causes []string
		for _, cause := range anyList(m["causes"]) {
			causes = append(causes, fmt.Sprint(cause))
		}
		fmt.Fprintf(out, "%s  %v %s  %vs a request  %s\n", id, m["started_at"], ended, m["seconds"], strings.Join(causes, "+"))
	}
	if want != 0 {
		fmt.Fprintf(os.Stderr, "no slow spell %d is recorded\n", want)
		return 1
	}
	return 0
}
