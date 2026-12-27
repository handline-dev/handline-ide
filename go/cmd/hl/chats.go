package main

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// chatsCmd is hl chats list|read|search|continue: the person's own Claude Code and Codex chats on the machine that holds them, from chats.*.
func chatsCmd(c *hlclient.Client, args []string) (int, bool) {
	if len(args) == 0 {
		return wrongArgs("list, read, search or continue")
	}
	verb, args := args[0], args[1:]
	p, ok := parse(args, []string{"--folder", "--since", "--page", "--machine", "--agent"}, nil, nil)
	if !ok {
		return 0, false
	}
	params := map[string]any{}
	if v, has := p.opt("--machine"); has {
		params["machine"] = v
	}
	if v, has := p.opt("--folder"); has {
		params["folder"] = v
	}
	if v, has := p.opt("--since"); has {
		days, err := strconv.Atoi(strings.TrimSuffix(v, "d"))
		if err != nil {
			return wrongArgs("--since is a number of days, such as 30d")
		}
		params["since_days"] = days
	}
	if verb == "continue" {
		return chatsContinue(c, p, params)
	}
	var method string
	switch verb {
	case "list":
		method = "chats.list"
		if len(p.pos) != 0 {
			return 0, false
		}
	case "read":
		method = "chats.read"
		if len(p.pos) != 1 {
			return 0, false
		}
		params["id"] = p.pos[0]
		if v, has := p.opt("--page"); has {
			page, err := strconv.Atoi(v)
			if err != nil {
				return wrongArgs("--page is a number")
			}
			params["page"] = page
		}
	case "search":
		method = "chats.search"
		if len(p.pos) == 0 {
			return 0, false
		}
		params["words"] = p.pos
	default:
		return wrongArgs("list, read, search or continue, not %s", verb)
	}
	var got obj
	var err error
	if verb == "list" {
		got, err = chatsListAll(c.Call, params)
	} else {
		got, err = c.Call(method, params)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl chats %s: %v\n", verb, err)
		return 1, true
	}
	fmt.Print(map[string]func(obj) string{"list": chatsListText, "read": chatsReadText, "search": chatsSearchText}[verb](got))
	return 0, true
}

// chatsListPage is the most chats chats.list returns in one call; a shorter page is the end.
const chatsListPage = 50

// chatsListAll asks chats.list page after page, each from the last time and id of the page before, until a short page: the chats of the whole
// --since window, newest first. A chat resumed in another folder comes twice; the first is kept.
func chatsListAll(call func(string, map[string]any) (obj, error), params map[string]any) (obj, error) {
	all := []any{}
	seen := map[string]bool{}
	for {
		got, err := call("chats.list", params)
		if err != nil {
			return nil, err
		}
		page := list(got, "chats")
		for _, ch := range page {
			if id := str(ch, "id"); !seen[id] {
				seen[id] = true
				all = append(all, ch)
			}
		}
		if len(page) < chatsListPage {
			return obj{"chats": all}, nil
		}
		end := page[len(page)-1]
		before, beforeID := str(end, "last"), str(end, "id")
		if before == "" || beforeID == "" || (before == fmt.Sprint(params["before"]) && beforeID == fmt.Sprint(params["before_id"])) {
			return obj{"chats": all}, nil
		}
		params["before"], params["before_id"] = before, beforeID
	}
}

func chatsListText(got obj) string {
	var b strings.Builder
	tw := tabwriter.NewWriter(&b, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tTOOL\tLAST\tMSGS\tBRANCH\tFOLDER\tFIRST ASK")
	for _, ch := range list(got, "chats") {
		last, _ := time.Parse(time.RFC3339, str(ch, "last"))
		fmt.Fprintf(tw, "%s\t%s\t%s\t%d\t%s\t%s\t%s\n", str(ch, "id"), str(ch, "tool"), last.Local().Format("01-02 15:04"), num(ch, "messages"),
			str(ch, "branch"), str(ch, "folder"), str(ch, "title"))
	}
	tw.Flush()
	return b.String()
}

func chatsReadText(got obj) string {
	page, pages := num(got, "page"), num(got, "pages")
	text := fmt.Sprintf("chat %s (%s) in %s: page %d of %d\n\n%s", str(got, "id"), str(got, "tool"), str(got, "folder"), page, pages, str(got, "text"))
	if page < pages {
		text += fmt.Sprintf("\nnext: hl chats read %s --page %d\n", str(got, "id"), page+1)
	}
	return text
}

func chatsSearchText(got obj) string {
	hits := list(got, "hits")
	if len(hits) == 0 {
		return "no chat says that\n"
	}
	var b strings.Builder
	for _, h := range hits {
		fmt.Fprintf(&b, "%s page %d: %s\n", str(h, "id"), num(h, "page"), str(h, "line"))
	}
	return b.String()
}

// chatsContinue is hl chats continue <id> [--agent <name>]: the agent (the one running this, unless named) takes over the chat from a
// note made from it and restarts fresh from it.
func chatsContinue(c *hlclient.Client, p parsed, params map[string]any) (int, bool) {
	if len(p.pos) != 1 {
		return 0, false
	}
	agent, _ := p.opt("--agent")
	if agent == "" {
		agent = c.CurrentAgent()
	}
	if agent == "" {
		fmt.Fprintln(os.Stderr, "hl chats continue: name the agent with --agent: $HANDLINE_AGENT is unset")
		return 1, true
	}
	params["agent"], params["chat"], params["request_id"] = agent, p.pos[0], newRequestID()
	delete(params, "folder")
	delete(params, "since_days")
	got, err := c.Call("chats.continue", params)
	if err != nil {
		fmt.Fprintf(os.Stderr, "hl chats continue: %v\n", err)
		return 1, true
	}
	fmt.Println(str(got, "said"))
	return 0, true
}
