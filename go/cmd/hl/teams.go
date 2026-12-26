package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// teamCmd is hl team: who the caller may reach, and the teams its workspace's agents are grouped in: new, move, rename, remove, undo and
// history.
func teamCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 || looksLikeOption(args[0]) {
		return teamList(c, args)
	}
	sub, rest := args[0], args[1:]
	if sub == "history" {
		return teamHistory(c, rest)
	}
	if sub == "templates" {
		return teamTemplates(c, rest)
	}
	least := map[string]int{"new": 2, "move": 2, "rename": 2, "remove": 1, "undo": 1}[sub]
	p, ok := parse(rest, []string{"--workspace", "--say"}, nil, nil)
	if !ok || least == 0 || len(p.pos) < least || len(p.pos) > least && sub != "new" {
		return 0, false
	}
	change := 0
	if sub == "undo" {
		if change, ok = integer(p.pos[0]); !ok {
			return wrongArgs("hl team undo <change>: a change's number, as hl team history shows it")
		}
	}
	if !asking(c, "change the teams") {
		return 1, true
	}
	params, ok := workspaceParams(c, p, "team")
	if !ok {
		return 1, true
	}
	if sub == "undo" {
		params["change"] = change
		return said(c.Write("teams.undo", params)), true
	}
	op := map[string]any{"op": sub}
	switch sub {
	case "new":
		op["op"], op["name"], op["agents"] = "make", p.pos[0], p.pos[1:]
	case "move":
		op["agent"], op["team"] = p.pos[0], nil
		if !strings.EqualFold(p.pos[1], "none") {
			if op["team"], ok = teamID(c, params["workspace"], p.pos[1]); !ok {
				return 1, true
			}
		}
	default:
		if op["team"], ok = teamID(c, params["workspace"], p.pos[0]); !ok {
			return 1, true
		}
		if sub == "rename" {
			op["name"] = p.pos[1]
		}
	}
	params["op"] = op
	return said(c.Write("teams.change", params)), true
}

// teamID is the id of workspace's team called name, letter case aside; false, said, when it has none.
func teamID(c *hlclient.Client, workspace any, name string) (int64, bool) {
	got, err := c.Call("workspaces.list", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the teams cannot be read: %v\n", err)
		return 0, false
	}
	var names []string
	for _, w := range list(got, "workspaces") {
		if str(w, "key") != workspace {
			continue
		}
		for _, t := range list(w, "teams") {
			if strings.EqualFold(str(t, "name"), name) {
				return num(t, "id"), true
			}
			names = append(names, str(t, "name"))
		}
	}
	if len(names) == 0 {
		fmt.Println("the workspace has no teams: hl team new <name> <agent> ... makes one")
	} else {
		fmt.Printf("no team %s: the teams are %s\n", textsafe.Oneline(name), textsafe.Oneline(strings.Join(names, ", ")))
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

func teamHistory(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--workspace"}, []string{"--json"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params, ok := workspaceParams(c, p, "team")
	if !ok {
		return 1, true
	}
	got, err := c.Call("teams.changes", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the teams' changes cannot be read: %v\n", err)
		return 1, true
	}
	changes := list(got, "changes")
	if p.flags["--json"] {
		out, _ := json.MarshalIndent(changes, "", "  ")
		fmt.Println(string(out))
		return 0, true
	}
	if len(changes) == 0 {
		fmt.Println("no changes")
	}
	for _, ch := range changes {
		line := fmt.Sprintf("%v  %s  %s  %s", ch["id"], str(ch, "at"), str(ch, "by"), textsafe.Oneline(str(ch, "what")))
		if s := str(ch, "said"); s != "" {
			line += ": " + textsafe.Oneline(s)
		}
		if ch["undone_by"] != nil {
			line += fmt.Sprintf("  (undone by %v)", ch["undone_by"])
		}
		fmt.Println(line)
	}
	return 0, true
}
