package daemon

import (
	"net/http"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/portpipe"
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
		http.Error(w, "refused: no live paired device's token in Authorization: Bearer", http.StatusUnauthorized)
		return
	}
	back, found := n.d.webtabs.Claim(r.URL.Query().Get("back"), dev.ID)
	switch {
	case !found:
		http.Error(w, "refused: no page waits for this back-dial", http.StatusNotFound)
		return
	case back == nil:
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
