package hlclient

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/internal/holepunch"
)

// OpenPath finds a direct path to home's master on another network (docs/relay.md, The direct path): the two trade their offers on the
// master's /direct over the relay, inside the session sealed to the master's key, with token, this machine's device token.
// ctx ends the search.
func OpenPath(ctx context.Context, home, token string, set holepunch.Settings) (*holepunch.Path, error) {
	if _, err := RelayDialer(home); err != nil { // before the STUN servers are asked
		return nil, err
	}
	side, err := holepunch.Gather(set)
	if err != nil {
		return nil, fmt.Errorf("no direct path: %w", err)
	}
	theirs, err := tradeOffers(home, token, side.Offer())
	if err != nil {
		side.Close()
		return nil, err
	}
	return side.Dial(ctx, theirs)
}

func tradeOffers(home, token string, mine holepunch.Offer) (theirs holepunch.Offer, err error) {
	ws, err := DialRelayDoor(home, "/direct", http.Header{"Authorization": {"Bearer " + token}})
	if err != nil {
		return theirs, err
	}
	defer ws.Close()
	_ = ws.SetWriteDeadline(time.Now().Add(RelayWait))
	_ = ws.SetReadDeadline(time.Now().Add(RelayWait))
	if err := ws.WriteJSON(mine); err != nil {
		return theirs, fmt.Errorf("no direct path: the offer was not sent: %w", err)
	}
	if err := ws.ReadJSON(&theirs); err != nil {
		return theirs, fmt.Errorf("no direct path: the main computer made no offer: %w", err)
	}
	return theirs, nil
}

// DialPath opens path (with its query) on the master's door over p, as DialDoor does at its address, with header.
func DialPath(p *holepunch.Path, path string, header http.Header) (*websocket.Conn, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	wd := websocket.Dialer{NetDialContext: func(ctx context.Context, _, _ string) (net.Conn, error) { return p.Open(ctx) }, HandshakeTimeout: 10 * time.Second}
	ws, resp, err := wd.DialContext(ctx, "ws://master"+path, header)
	if err = refusedBy(resp, err); err != nil {
		return nil, fmt.Errorf("cannot reach the main computer on the direct path: %w", err)
	}
	return ws, nil
}
