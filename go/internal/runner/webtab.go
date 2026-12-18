package runner

import (
	"errors"
	"net/http"
	"net/url"
	"strings"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/internal/webtab"
	"github.com/handline/handline/go/protocol/rpc"
)

// tabsDoor is this machine's endpoint for its agents' web tabs, made at the first one the master gives; nil once the runner stopped.
func (r *Runner) tabsDoor() *webtab.RunnerDoor {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.tabs == nil && !r.stopped {
		r.tabs = &webtab.RunnerDoor{Dial: r.dialTab, Page: r.tabPage}
	}
	return r.tabs
}

// swapEndpoint is a webtab call's answer as the agent is given it: the endpoint the master gave, on the master's loopback, is swapped for
// one on this machine's, which reaches the master's door for the page's socket.
func (r *Runner) swapEndpoint(agent, name string, answer any) (any, error) {
	res, _ := answer.(map[string]any)
	if !strings.HasPrefix(name, "webtab.") || res == nil {
		return answer, nil
	}
	endpoint, _ := res["endpoint"].(string)
	tab, _ := res["tab"].(string)
	if endpoint == "" || tab == "" {
		return answer, nil
	}
	door := r.tabsDoor()
	if door == nil {
		return nil, rpc.Refused("the runner is stopping", "state", "")
	}
	here, err := door.Swap(agent, tab, endpoint)
	if err != nil {
		return nil, rpc.Refused("the runner could not serve the web tab's page: "+err.Error(), "state", "")
	}
	out := make(map[string]any, len(res))
	for k, v := range res {
		out[k] = v
	}
	out["endpoint"] = here
	return out, nil
}

// dialTab is the master's door at /webtab?page=<token> with this machine's device token: the socket of the page an agent here was given.
// A refusal is passed on with the master's status and line, and no address.
func (r *Runner) dialTab(token string) (*websocket.Conn, error) {
	m := r.master()
	ws, err := hlclient.DialDoor(m.Addr, m.Fingerprint, "/webtab?page="+url.QueryEscape(token), http.Header{"Authorization": {"Bearer " + m.Token}})
	var refused *hlclient.DoorRefused
	switch {
	case errors.As(err, &refused):
		return nil, &webtab.PageRefused{Status: refused.Status, Msg: strings.TrimPrefix(refused.Said, "refused: ")}
	case err != nil:
		return nil, errors.New("the main computer cannot be reached now")
	}
	return ws, nil
}

// tabPage is the address and title of agent's tab as the master lists it, "" for each when it cannot be asked.
func (r *Runner) tabPage(agent, tab string) (string, string) {
	l := r.linked()
	if l == nil {
		return "", ""
	}
	res, err := l.Call("node.forward", map[string]any{"agent": agent, "method": "webtab.list", "client": "hl"}, hlclient.DeadlineOf("webtab.list"))
	if err != nil {
		return "", ""
	}
	rows, _ := res["tabs"].([]any)
	for _, row := range rows {
		if m, _ := row.(map[string]any); m != nil && m["tab"] == tab {
			address, _ := m["url"].(string)
			title, _ := m["title"].(string)
			return address, title
		}
	}
	return "", ""
}
