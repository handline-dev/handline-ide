package main

import (
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/internal/browser"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/webtab"
)

// The app's web tabs (webtab.*): an agent on the app's machine drives one beside its chat, which the person sees and can take.

// held is err when it is the daemon's refusal of this moment (a person has the page, or it is not the agent's yet): the agent hears it,
// and its own browser is no way round it. Any other failure is no web tab.
func held(err error) error {
	var refused *hlclient.RPCError
	if errors.As(err, &refused) && (refused.Data["gate"] == "input_holder" || refused.Data["gate"] == webtab.ErrAwayGate || refused.Data["gate"] == webtab.StoppedGate || closedByPerson(err)) {
		return err
	}
	return nil
}

// closedByPerson says the refusal is the person having closed the agent's web tab: until it opens or picks one, its verbs are refused,
// not sent to its own browser.
func closedByPerson(err error) bool {
	var refused *hlclient.RPCError
	return errors.As(err, &refused) && refused.Data["gate"] == webtab.ErrClosedGate
}

// webTab is the app's web tab the agent uses, nil when it uses none or the daemon serves none. moved is the machine a person moved its
// page to since its last call, "" for none.
func webTab(c *hlclient.Client) (b *browser.Browser, moved string, err error) {
	res, err := c.Call("webtab.mine", map[string]any{})
	if err != nil {
		return nil, "", held(err)
	}
	if endpoint, _ := res["endpoint"].(string); endpoint != "" {
		moved, _ = res["moved"].(string)
		return atTab(res, endpoint), moved, nil
	}
	return nil, "", nil
}

// atTab is the web tab at endpoint as the daemon answered it, with the machine it is on.
func atTab(res map[string]any, endpoint string) *browser.Browser {
	b := browser.AtTab(endpoint)
	b.On, _ = res["machine"].(string)
	return b
}

// movedLine says a person moved the agent's page to machine: the refs it read before are another page's.
func movedLine(machine string) string {
	return "your page moved to " + machine + ", where a person opened it: what you read of it before is gone, so read it again (hl browser read --tree)"
}

// movedRefuses says a verb is not done on a page that moved since the agent last read it: one that acts on what it read.
func movedRefuses(verb string) bool {
	switch verb {
	case "open", "read", "shot", "tab", "back", "forward", "reload", "wait", "console", "network", "viewport", "eval":
		return false
	}
	return true
}

// openWebTab is the agent's web tab readied for url, a new one the app opens when it has none; nil with why when there is none to have (no app, another
// machine, a daemon that cannot be asked): the agent's own browser is used then.
func openWebTab(c *hlclient.Client, url string) (b *browser.Browser, why string, err error) {
	res, err := c.Call("webtab.open", map[string]any{"url": url, "request_id": newRequestID()})
	if err := held(err); err != nil {
		return nil, "", err
	}
	endpoint, why := pickWebTab(res, err)
	if endpoint == "" {
		return nil, why, nil
	}
	if moved, _ := res["moved"].(string); moved != "" {
		fmt.Println(movedLine(moved))
	}
	return atTab(res, endpoint), "", nil
}

// pickWebTab is webtab.open's answer as the endpoint to drive, or why there is none.
func pickWebTab(res map[string]any, err error) (endpoint, why string) {
	if err != nil {
		var refused *hlclient.RPCError
		if errors.As(err, &refused) {
			return "", refused.Message
		}
		return "", err.Error()
	}
	if endpoint, _ = res["endpoint"].(string); endpoint == "" {
		return "", "the daemon gave no web tab"
	}
	return endpoint, ""
}

// releaseWebTab lets go of the agent's web tab (closing it when it was opened for the agent), and says whether it had one.
func releaseWebTab(c *hlclient.Client) (bool, error) {
	b, _, err := webTab(c)
	if closedByPerson(err) { // its own browser is asked for: the refusal ends
		_, err = c.Call("webtab.release", map[string]any{"request_id": newRequestID()})
		return false, err
	}
	if b == nil {
		return false, err
	}
	_, err = c.Call("webtab.release", map[string]any{"request_id": newRequestID()})
	return true, err
}

// webTabRows are the app's web tabs, the agent's own first, numbered from 1 as hl browser tab takes them.
func webTabRows(c *hlclient.Client) (served bool, rows []map[string]any, err error) {
	res, err := c.Call("webtab.list", map[string]any{})
	if err != nil {
		return false, nil, err
	}
	served, _ = res["served"].(bool)
	list, _ := res["tabs"].([]any)
	for _, r := range list {
		if m, ok := r.(map[string]any); ok {
			rows = append(rows, m)
		}
	}
	return served, rows, nil
}

// webTabLines says each web tab: * marks the agent's, and who else uses one.
func webTabLines(agent string, rows []map[string]any) string {
	var out strings.Builder
	for i, r := range rows {
		user, _ := r["user"].(string)
		mark := " "
		if user == agent {
			mark = "*"
		}
		title, _ := r["title"].(string)
		url, _ := r["url"].(string)
		fmt.Fprintf(&out, "%s %d  %s  %s", mark, i+1, title, url)
		if on, _ := r["machine"].(string); on != "" {
			fmt.Fprintf(&out, "  on %s", on)
		}
		if user != "" && user != agent {
			fmt.Fprintf(&out, "  (%s is using it)", user)
		}
		out.WriteString("\n")
	}
	return strings.TrimSuffix(out.String(), "\n")
}

// webTabVerb is hl browser tab on the app's web tabs: the list, tab <n> to drive one (one the person opened too), tab close <n> for one
// opened for the agent. It says the list after.
func webTabVerb(c *hlclient.Client, p parsed) (string, error) {
	agent := c.CurrentAgent()
	_, rows, err := webTabRows(c)
	if err != nil {
		return "", err
	}
	nth := func(s string) (string, error) {
		n, _ := atoi(s)
		if n < 1 || n > len(rows) {
			return "", fmt.Errorf("there is no web tab %d", n)
		}
		id, _ := rows[n-1]["tab"].(string)
		return id, nil
	}
	switch {
	case len(p.pos) == 0:
	case p.pos[0] == "new":
		return "", errors.New("a web tab opens with hl browser open <url>; another one for you is not opened beside it")
	case p.pos[0] == "close":
		id, err := nth(p.pos[1])
		if err == nil {
			_, err = c.Call("webtab.close", map[string]any{"tab": id, "request_id": newRequestID()})
		}
		if err != nil {
			return "", err
		}
	default:
		id, err := nth(p.pos[0])
		if err == nil {
			_, err = c.Call("webtab.use", map[string]any{"tab": id, "request_id": newRequestID()})
		}
		if err != nil {
			return "", err
		}
	}
	if _, rows, err = webTabRows(c); err != nil {
		return "", err
	}
	return webTabLines(agent, rows), nil
}
