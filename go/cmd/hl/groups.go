package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/textsafe"
)

// groupCmd is hl group: the groups a workspace's agents are put in: new, move, rename, remove, undo and history.
func groupCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return 0, false
	}
	sub, rest := args[0], args[1:]
	if sub == "history" {
		return groupHistory(c, rest)
	}
	least := map[string]int{"new": 2, "move": 2, "rename": 2, "remove": 1, "undo": 1}[sub]
	p, ok := parse(rest, []string{"--workspace", "--say"}, nil, nil)
	if !ok || least == 0 || len(p.pos) < least || len(p.pos) > least && sub != "new" {
		return 0, false
	}
	change := 0
	if sub == "undo" {
		if change, ok = integer(p.pos[0]); !ok {
			return wrongArgs("hl group undo <change>: a change's number, as hl group history shows it")
		}
	}
	if !asking(c, "change the groups") {
		return 1, true
	}
	params, ok := workspaceParams(c, p, "group")
	if !ok {
		return 1, true
	}
	if sub == "undo" {
		params["change"] = change
		return said(c.Write("groups.undo", params)), true
	}
	op := map[string]any{"op": sub}
	switch sub {
	case "new":
		op["op"], op["name"], op["agents"] = "make", p.pos[0], p.pos[1:]
	case "move":
		op["agent"], op["group"] = p.pos[0], nil
		if !strings.EqualFold(p.pos[1], "none") {
			if op["group"], ok = groupID(c, params["workspace"], p.pos[1]); !ok {
				return 1, true
			}
		}
	default:
		if op["group"], ok = groupID(c, params["workspace"], p.pos[0]); !ok {
			return 1, true
		}
		if sub == "rename" {
			op["name"] = p.pos[1]
		}
	}
	params["op"] = op
	return said(c.Write("groups.change", params)), true
}

// oldGroupWords are the hl team words that moved to hl group: hl team answers them with the new command for a release.
var oldGroupWords = []string{"new", "move", "rename", "remove", "undo", "history"}

// teamMoved is the answer to hl team <sub> ... for a sub that is now hl group <sub> ...
func teamMoved(sub string) (int, bool) {
	fmt.Printf("hl team %s is now hl group %s: the agents of a workspace are put in groups, and a team is the people and machines\n", sub, sub)
	return 1, true
}

// groupID is the id of workspace's group called name, letter case aside; false, said, when it has none.
func groupID(c *hlclient.Client, workspace any, name string) (int64, bool) {
	got, err := c.Call("workspaces.list", nil)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the groups cannot be read: %v\n", err)
		return 0, false
	}
	var names []string
	for _, w := range list(got, "workspaces") {
		if str(w, "key") != workspace {
			continue
		}
		for _, t := range list(w, "groups") {
			if strings.EqualFold(str(t, "name"), name) {
				return num(t, "id"), true
			}
			names = append(names, str(t, "name"))
		}
	}
	if len(names) == 0 {
		fmt.Println("the workspace has no groups: hl group new <name> <agent> ... makes one")
	} else {
		fmt.Printf("no group %s: the groups are %s\n", textsafe.Oneline(name), textsafe.Oneline(strings.Join(names, ", ")))
	}
	return 0, false
}

func groupHistory(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--workspace"}, []string{"--json"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params, ok := workspaceParams(c, p, "group")
	if !ok {
		return 1, true
	}
	got, err := c.Call("groups.changes", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the groups' changes cannot be read: %v\n", err)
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
