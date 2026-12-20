package main

import (
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// runOnWait is how long a run elsewhere may go without a word from the daemon, which sends one each minute however quiet the command.
const runOnWait = 5 * time.Minute

// runOn runs command on machine on through the main computer (lease.run), or where the sharing policy places it when on is "", its
// output written here as it comes, and is its exit code. False when it did not run there: the caller runs it here, once, after a line
// saying why unless the policy placed it here. A machine on names that is not in the cluster is refused: nothing runs.
func runOn(c *hlclient.Client, agent, on string, command []string) (int, bool) {
	dir, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl use: %v; running it here\n", err)
		return 0, false
	}
	argv := make([]any, len(command))
	for i, a := range command {
		argv[i] = a
	}
	params := map[string]any{"agent": agent, "dir": dir, "argv": argv}
	if on != "" {
		params["on"] = on
	}
	long := *c
	long.Deadline = runOnWait
	got, err := long.CallNotified("lease.run", params,
		func(method string, p map[string]any) {
			data, derr := base64.StdEncoding.DecodeString(str(p, "data"))
			if method != "lease.run.output" || derr != nil {
				return
			}
			if num(p, "fd") == 2 {
				os.Stderr.Write(data)
			} else {
				os.Stdout.Write(data)
			}
		})
	var rpcErr *hlclient.RPCError
	if on != "" && errors.As(err, &rpcErr) && rpcErr.Code == "not_found" { // a run asked for elsewhere never goes local unsaid
		fmt.Fprintf(os.Stderr, "hl use: %s; nothing ran\n", rpcErr.Message)
		return 1, true
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl use: %v; running it here\n", err)
		return 0, false
	}
	if got["here"] == true {
		return 0, false
	}
	if home := str(got, "home"); home != "" {
		fmt.Fprintf(os.Stderr, "hl use: %s; running it here\n", home)
		return 0, false
	}
	code := int(num(got, "exit"))
	if why := str(got, "changes"); why != "" {
		fmt.Fprintf(os.Stderr, "hl use: what it changed on %s did not come back: %s\n", str(got, "machine"), why)
		if code == 0 {
			code = 1
		}
	}
	return code, true
}
