package main

import (
	"fmt"
	"slices"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// teamCmd is hl team: who the caller may reach, grouped as its workspace groups them, and the shipped team templates. The words that
// were its own once (new, move, rename, remove, undo, history) are hl group's now.
func teamCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 || looksLikeOption(args[0]) {
		return teamList(c, args)
	}
	if args[0] == "templates" {
		return teamTemplates(c, args[1:])
	}
	if slices.Contains(oldGroupWords, args[0]) {
		return teamMoved(args[0])
	}
	return 0, false
}

// teamTemplates lists the shipped team templates, a key, its agents and one line each, or prints the one named whole.
func teamTemplates(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, nil, nil, nil)
	if !ok || len(p.pos) > 1 {
		return 0, false
	}
	got, err := c.Call("team.templates", map[string]any{})
	if err != nil {
		fmt.Println(err)
		return 1, true
	}
	teams := list(got, "teams")
	if len(p.pos) == 1 {
		for _, t := range teams {
			if str(t, "key") != p.pos[0] {
				continue
			}
			fmt.Printf("# %s\n\n%s\n\n", textsafe.Oneline(str(t, "title")), textsafe.Oneline(str(t, "line")))
			for _, a := range list(t, "agents") {
				fmt.Printf("- %s: %s\n", textsafe.Oneline(str(a, "title")), textsafe.Oneline(str(a, "does")))
			}
			if text := str(t, "text"); text != "" {
				fmt.Printf("\n%s\n", text)
			}
			return 0, true
		}
		fmt.Printf("no team template %s: hl team templates lists them\n", textsafe.Oneline(p.pos[0]))
		return 1, true
	}
	if len(teams) == 0 {
		fmt.Println("no team templates")
	}
	for _, t := range teams {
		fmt.Printf("%s  (%d agents)  %s\n", str(t, "key"), len(list(t, "agents")), textsafe.Oneline(str(t, "line")))
	}
	return 0, true
}
