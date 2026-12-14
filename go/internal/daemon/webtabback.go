package daemon

import (
	"errors"
	"net/http"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/portpipe"
	"github.com/handline/handline/go/internal/webtab"
)

// backWebTab is the door's /webtab?back=<id>: the app on another of the owner's machines dials it for the socket of its page an agent
// opens on this machine (webtab_dial), and only that machine's own device token takes it.
func (n *netDoors) backWebTab(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request) {
	token, ok := n.deviceToken(w, r)
	if !ok {
		return
	}
	dev, known := n.d.dev.ByToken(token)
	if !known {
		n.cfg.Log("webtab: a back-dial was refused: its token is no live paired device's")
		http.Error(w, "refused: no live paired device's token in Authorization: Bearer", http.StatusUnauthorized)
		return
	}
	if r.URL.Query().Has("page") {
		n.runnerWebTab(l, up, w, r, token, dev.ID, dev.Node)
		return
	}
	back, found := n.d.webtabs.Claim(r.URL.Query().Get("back"), dev.ID)
	switch {
	case !found:
		n.cfg.Log("webtab: a back-dial from device %s was refused: no page waits for it (it came too late, or its page was closed)", dev.ID)
		http.Error(w, "refused: no page waits for this back-dial", http.StatusNotFound)
		return
	case back == nil:
		n.cfg.Log("webtab: a back-dial from device %s was refused: its page asked another device's app", dev.ID)
		http.Error(w, "refused: the token is not the device's this page asked", http.StatusForbidden)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		back.Deliver(nil)
		return
	}
	closeWS := portpipe.Closer(ws)
	leave, ok := n.holdPort(l, ws, token, closeWS)
	if !ok {
		closeWS()
		back.Deliver(nil)
		return
	}
	defer leave()
	back.Deliver(ws)
}

// runnerWebTab is the door's /webtab?page=<token>: a runner dials it for the page of the web tab one of its agents was given, by the
// token of the endpoint it was given here, and the socket is joined to that page. Only that runner's own device token takes it.
func (n *netDoors) runnerWebTab(l *networkListener, up *websocket.Upgrader, w http.ResponseWriter, r *http.Request, token, device, node string) {
	endpoint, err := n.d.webtabs.ForRunner(r.URL.Query().Get("page"), node)
	var page *websocket.Conn
	if err == nil {
		page, err = webtab.DialPage(endpoint)
	}
	if err != nil {
		status := http.StatusBadGateway
		var refused *webtab.PageRefused
		if errors.As(err, &refused) {
			status = refused.Status
		}
		http.Error(w, "refused: "+err.Error(), status)
		return
	}
	ws, err := up.Upgrade(w, r, nil)
	if err != nil {
		page.Close()
		return
	}
	closeBoth := portpipe.Closer(ws, page)
	leave, ok := n.holdPort(l, ws, token, closeBoth)
	if !ok {
		closeBoth()
		return
	}
	defer leave()
	in, out := func(int) {}, func(int) {}
	if meter := n.d.webtabs.Hooks.Meter; meter != nil {
		in, out = meter(device)
	}
	webtab.Join(ws, page, in, out)
}
