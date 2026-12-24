package main

import (
	"errors"
	"fmt"
	"os"

	"github.com/handline/handline/go/internal/hlclient"
)

// browserLogin is hl browser login "<what for>": the agent says its page needs a person's login. The daemon shows it on the agent's page
// and waits until the person who took the page has given it back, so the agent goes on without anyone writing that they are done. Past
// its wait it says it still waits, and the agent calls again. The password is never the agent's.
func browserLogin(c *hlclient.Client, rest []string) (int, bool) {
	if len(rest) != 1 || rest[0] == "" {
		return wrongArgs("login takes what the login is for, in quotes")
	}
	res, err := c.Call("screen.need", map[string]any{"source": "browser", "for": rest[0]})
	var refused *hlclient.RPCError
	switch {
	case errors.As(err, &refused):
		fmt.Fprintln(os.Stderr, "hl browser login: "+refused.Error())
		return 1, true
	case err != nil:
		fmt.Fprintln(os.Stderr, "hl browser login: "+err.Error())
		return 1, true
	}
	if done, _ := res["done"].(bool); done {
		fmt.Println("the person is done: go on (read the page to see where it is now)")
		return 0, true
	}
	fmt.Println("still waiting for the person: run hl browser login again to keep waiting")
	return 0, true
}
