package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/office"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/taskboard/attachments"
)

// officeCmd shows and changes the caller's team office in the town: `hl office [show]`, `hl office kinds`, `hl office history`, and
// place, move, turn, remove, hang, unhang and undo, each sent from the version just read. Squares are counted from 1 at the office's left
// back corner, as it is shown.
func officeCmd(c *hlclient.Client, args []string) (int, bool) {
	sub, rest := "show", args
	if len(args) > 0 && !looksLikeOption(args[0]) {
		sub, rest = args[0], args[1:]
	}
	switch sub {
	case "show":
		return officeShow(c, rest)
	case "kinds":
		if len(rest) != 0 {
			return 0, false
		}
		officeKinds()
		return 0, true
	case "history":
		return officeHistory(c, rest)
	case "undo":
		p, ok := parse(rest, []string{"--workspace", "--say"}, nil, nil)
		n, isNum := 0, false
		if ok && len(p.pos) == 1 {
			n, isNum = integer(p.pos[0])
		}
		if !isNum {
			return wrongArgs("hl office undo <change>: a change's number, as hl office history shows it")
		}
		if !asking(c, "undo an office change") {
			return 1, true
		}
		params, ok := workspaceParams(c, p, "office")
		if !ok {
			return 1, true
		}
		params["change"] = n
		return said(c.Write("office.undo", params)), true
	}
	op, ok := officeOp(sub, rest)
	if !ok {
		return 0, false
	}
	return officeChange(c, op), true
}

// officeChangeArgs is one change as hl office sends it: its op, and the command line's options.
type officeChangeArgs struct {
	op office.Op
	p  parsed
}

func officeOp(sub string, args []string) (officeChangeArgs, bool) {
	p, ok := parse(args, []string{"--workspace", "--say", "--title", "--at"}, []string{"--dry-run"}, nil)
	if !ok {
		return officeChangeArgs{}, false
	}
	op := office.Op{Op: sub}
	want := map[string]int{"place": 2, "move": len(p.pos), "turn": 1, "remove": 1, "hang": 3, "unhang": 2}[sub]
	if sub == "hang" && len(p.pos) == 1 {
		return hangOne(p)
	}
	if want == 0 || len(p.pos) != want {
		return officeChangeArgs{}, false
	}
	switch sub {
	case "place":
		at, ok := squareArg(p.pos[1])
		if !ok {
			wrongArgs("hl office place <kind> <column>,<row>: the square its left back corner stands on, from 1,1")
			return officeChangeArgs{}, false
		}
		op.Kind, op.At = p.pos[0], &[2]int{at[0] - 1, at[1] - 1}
	case "move":
		by, ok := moveArg(p.pos[1:])
		if !ok {
			wrongArgs("hl office move <piece> <left|right|back|front> [squares] ...: such as right 2 back 1")
			return officeChangeArgs{}, false
		}
		op.Piece, op.By = p.pos[0], &by
	case "turn", "remove":
		op.Piece = p.pos[0]
	case "hang":
		op.Piece, op.Pin = p.pos[0], &office.PinIn{Kind: p.pos[1], Ref: p.pos[2]}
		op.Pin.Title, _ = p.opt("--title")
		if (op.Pin.Kind == "file" || op.Pin.Kind == "picture") && !attachments.ValidID(op.Pin.Ref) {
			op.Pin.Ref = absPaths([]string{op.Pin.Ref})[0]
		}
	case "unhang":
		op.Piece, op.PinID = p.pos[0], p.pos[1]
	}
	if _, has := p.opt("--title"); has && sub != "hang" {
		wrongArgs("--title is a hung thing's title, for hl office hang")
		return officeChangeArgs{}, false
	}
	if _, has := p.opt("--at"); has {
		wrongArgs("--at is where a thing hung with no piece goes, for hl office hang <https://... | /page | file path>")
		return officeChangeArgs{}, false
	}
	return officeChangeArgs{op, p}, true
}

// hangOne is a hang that names no piece: the daemon places a stand for the thing, whose kind is read from what is given.
func hangOne(p parsed) (officeChangeArgs, bool) {
	pin, why := pinOf(p.pos[0])
	if why != "" {
		wrongArgs("%s", why)
		return officeChangeArgs{}, false
	}
	pin.Title, _ = p.opt("--title")
	op := office.Op{Op: "hang", Pin: pin}
	if text, has := p.opt("--at"); has {
		at, ok := squareArg(text)
		if !ok {
			wrongArgs("--at <column>,<row>: the square it hangs near, from 1,1")
			return officeChangeArgs{}, false
		}
		op.At = &[2]int{at[0] - 1, at[1] - 1}
	}
	return officeChangeArgs{op, p}, true
}

// pinOf is what word names: a link by its https://, a local file there is (a picture by its first bytes), else an app page by its slash;
// or why it names nothing.
func pinOf(word string) (*office.PinIn, string) {
	if strings.HasPrefix(word, "https://") || strings.HasPrefix(word, "http://") {
		return &office.PinIn{Kind: "link", Ref: word}, ""
	}
	if st, err := os.Stat(word); err == nil && st.IsDir() {
		return nil, word + " is a folder: hang one file"
	} else if err != nil {
		if first, _, _ := strings.Cut(strings.TrimPrefix(word, "/"), "/"); strings.HasPrefix(word, "/") {
			if _, err := os.Lstat("/" + first); first != "" && err == nil { // a path of this machine, mistyped
				return nil, "no file " + word
			}
			return &office.PinIn{Kind: "page", Ref: word}, ""
		}
		return nil, "no file " + word + ": a link starts with https://, a page of the app with / (/tasks/12)"
	}
	f, err := os.Open(word)
	if err != nil {
		return nil, "cannot read " + word
	}
	defer f.Close()
	head := make([]byte, 16)
	n, _ := io.ReadFull(f, head)
	kind := "file"
	if attachments.Sniff(head[:n]) != "" {
		kind = "picture"
	}
	return &office.PinIn{Kind: kind, Ref: absPaths([]string{word})[0]}, ""
}

// squareArg reads "column,row", each from 1.
func squareArg(text string) ([2]int, bool) {
	a, b, ok := strings.Cut(text, ",")
	x, err1 := strconv.Atoi(strings.TrimSpace(a))
	y, err2 := strconv.Atoi(strings.TrimSpace(b))
	if !ok || err1 != nil || err2 != nil || x < 1 || y < 1 {
		return [2]int{}, false
	}
	return [2]int{x, y}, true
}

// moveArg reads directions, each followed by how many squares (1 when no number follows): [columns right, rows toward the front].
func moveArg(words []string) ([2]int, bool) {
	steps := map[string][2]int{"left": {-1, 0}, "right": {1, 0}, "back": {0, -1}, "front": {0, 1}}
	var by [2]int
	for i := 0; i < len(words); i++ {
		dir, ok := steps[words[i]]
		if !ok {
			return by, false
		}
		n := 1
		if i+1 < len(words) {
			if m, err := strconv.Atoi(words[i+1]); err == nil {
				if m < 1 {
					return by, false
				}
				n, i = m, i+1
			}
		}
		by[0], by[1] = by[0]+dir[0]*n, by[1]+dir[1]*n
	}
	return by, len(words) > 0
}

// workspaceParams is the workspace a command of verb (office, team) names (--workspace, else the asking agent's own) and what it says;
// false, said, when there is none.
func workspaceParams(c *hlclient.Client, p parsed, verb string) (map[string]any, bool) {
	ws, given := p.opt("--workspace")
	if !given {
		var err error
		if ws, err = ownWorkspace(c); err != nil {
			fmt.Fprintf(os.Stderr, "the workspace cannot be read: %v\n", err)
			return nil, false
		}
	}
	if ws == "" {
		fmt.Printf("name the workspace: --workspace w<n> (hl %s takes an agent's own when an agent asks)\n", verb)
		return nil, false
	}
	params := map[string]any{"workspace": ws}
	if s, ok := p.opt("--say"); ok {
		params["said"] = s
	}
	return params, true
}

// ownWorkspace is the asking agent's workspace key, "" for a person.
func ownWorkspace(c *hlclient.Client) (string, error) {
	who, err := c.Call("whoami", nil)
	if err != nil {
		return "", err
	}
	caller, _ := who["caller"].(map[string]any)
	if str(caller, "kind") != "agent" {
		return "", nil
	}
	got, err := c.Call("agents.list", nil)
	if err != nil {
		return "", err
	}
	for _, a := range list(got, "agents") {
		if str(a, "key") == str(caller, "key") {
			return str(a, "workspace"), nil
		}
	}
	return "", nil
}

func officeChange(c *hlclient.Client, a officeChangeArgs) int {
	if !asking(c, "change the office") {
		return 1
	}
	params, ok := workspaceParams(c, a.p, "office")
	if !ok {
		return 1
	}
	got, err := c.Call("office.get", map[string]any{"workspace": params["workspace"]})
	if err != nil {
		fmt.Fprintf(os.Stderr, "the office cannot be read: %v\n", err)
		return 1
	}
	params["base"], params["ops"] = got["version"], []office.Op{a.op}
	if a.p.flags["--dry-run"] {
		params["dry_run"] = true
	}
	ok, text, res := c.Written("office.change", params)
	if placed, _ := res["placed"].([]any); ok && res["proposal"] == nil && len(placed) > 0 {
		text += fmt.Sprintf(": placed %v", placed[0])
	}
	return said(ok, text)
}

func officeShow(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--workspace"}, []string{"--json"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params, ok := workspaceParams(c, p, "office")
	if !ok {
		return 1, true
	}
	got, err := c.Call("office.get", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the office cannot be read: %v\n", err)
		return 1, true
	}
	if p.flags["--json"] {
		out, _ := json.MarshalIndent(got, "", "  ")
		fmt.Println(string(out))
		return 0, true
	}
	raw, _ := json.Marshal(got["layout"])
	var l office.Layout
	if got["layout"] == nil || json.Unmarshal(raw, &l) != nil {
		fmt.Println("nobody has drawn this office yet: the founder opens it in the town once")
		return 0, true
	}
	may, _ := got["may"].(map[string]any)
	fmt.Printf("%s office, version %v, %d by %d squares; you may arrange: %v, hang: %v\n", str(got, "workspace"), got["version"],
		l.Cols(), l.Rows(), may["arrange"], may["hang"])
	for i, pc := range l.Pieces {
		at, size := l.Shown(i)
		line := fmt.Sprintf("%-4s %-12s at %d,%d  %dx%d", pc.ID, pc.Kind, at[0]+1, at[1]+1, size[0], size[1])
		if pc.Lock {
			line += "  locked"
		}
		if pc.Shared {
			line += "  shared"
		}
		fmt.Println(line)
		for _, pin := range pc.Pins {
			title := pin.Ref
			if pin.Title != "" {
				title = pin.Title + " (" + pin.Ref + ")"
			}
			fmt.Printf("       %s %s: %s, by %s\n", pin.ID, pin.Kind, textsafe.Oneline(title), pin.By)
		}
	}
	return 0, true
}

func officeKinds() {
	ids := make([]string, 0, len(office.Kinds))
	for id := range office.Kinds {
		ids = append(ids, id)
	}
	slices.SortFunc(ids, func(a, b string) int {
		if g := strings.Compare(office.Kinds[a].Group, office.Kinds[b].Group); g != 0 {
			return g
		}
		return strings.Compare(a, b)
	})
	for _, id := range ids {
		k := office.Kinds[id]
		w, d := k.Size()
		line := fmt.Sprintf("%-12s %-14s %-12s %dx%d", id, k.Label, k.Group, w, d)
		if len(k.Holds) > 0 {
			line += "  holds " + strings.Join(k.Holds, ", ")
		}
		fmt.Println(line)
	}
}

func officeHistory(c *hlclient.Client, args []string) (int, bool) {
	p, ok := parse(args, []string{"--workspace"}, []string{"--json"}, nil)
	if !ok || len(p.pos) != 0 {
		return 0, false
	}
	params, ok := workspaceParams(c, p, "office")
	if !ok {
		return 1, true
	}
	got, err := c.Call("office.changes", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "the office's changes cannot be read: %v\n", err)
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
		line := fmt.Sprintf("%v  %s  %s", ch["id"], str(ch, "at"), str(ch, "by"))
		if s := str(ch, "said"); s != "" {
			line += "  " + textsafe.Oneline(s)
		}
		if ch["undoes"] != nil {
			line += fmt.Sprintf("  (undoes %v)", ch["undoes"])
		}
		if ch["undone_by"] != nil {
			line += fmt.Sprintf("  (undone by %v)", ch["undone_by"])
		}
		fmt.Println(line)
	}
	return 0, true
}
