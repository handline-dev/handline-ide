package main

import (
	"fmt"
	"os"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
)

// secretsCmd lists the founder's secrets by name, never a value: `hl secrets [--agent <name> | --workspace <name>]`. A value is put in
// only through the app.
func secretsCmd(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--agent", "--workspace"}, nil, nil)
	if !ok || len(p.pos) > 0 {
		return 0, false
	}
	params := map[string]any{}
	for _, o := range []string{"--agent", "--workspace"} {
		if v, given := p.opt(o); given {
			params[strings.TrimPrefix(o, "--")] = v
		}
	}
	got, err := c.Call("secrets.list", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "could not read the secrets: %v\n", err)
		return 1, true
	}
	list := anyList(got["secrets"])
	if len(list) == 0 {
		fmt.Println("no secrets: the founder puts one in through the app")
	}
	for _, s := range list {
		m, _ := s.(map[string]any)
		fmt.Println(secretLine(m))
	}
	return 0, true
}

// secretLine marks a secret kept for runs only: no session has it in its env, and only `hl propose run --secret` may name it.
func secretLine(m map[string]any) string {
	where, _ := m["scope"].(string)
	if t, _ := m["target"].(string); t != "" {
		where += " " + t
	}
	if runs, _ := m["runs_only"].(bool); runs {
		where += "  runs only"
	}
	return fmt.Sprintf("%s  %s  set %v", m["name"], where, m["set_at"])
}
