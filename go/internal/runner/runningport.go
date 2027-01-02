package runner

import (
	"context"
	"errors"
	"net/http"
	"strconv"

	"github.com/gorilla/websocket"
	"github.com/handline/handline/go/internal/holepunch"
	"github.com/handline/handline/go/internal/housekeeping"
	"github.com/handline/handline/go/protocol/rpc"
)

func (r *Runner) openPortOnLink(method string, params map[string]any, onPath *holepunch.Path, relayed bool) (any, error) {
	dial := func(path string, header http.Header) (*websocket.Conn, error) {
		return r.dialDoorOn(onPath, relayed, path, header)
	}
	if method == "runner.running.open" {
		return r.runningOpen(params, dial)
	}
	return r.portOpen(params, dial)
}

func (r *Runner) runningOpen(params map[string]any, dial func(string, http.Header) (*websocket.Conn, error)) (any, error) {
	id, _ := params["id"].(string)
	thing, _ := params["thing"].(string)
	address, _ := params["address"].(string)
	machine, _ := params["machine"].(string)
	port, ok := rpc.AsInt(params["port"])
	if id == "" || thing == "" || address == "" || machine == "" || !ok || port < 1 || port > 65535 {
		return nil, rpc.BadRequestError("invalid running server", "thing", rpc.InvalidParams)
	}
	if r.cleaner == nil {
		return nil, rpc.Refused("running servers are unavailable", "running_503", "")
	}
	conn, err := r.cleaner.OpenServer(context.Background(), thing, address, int(port))
	if err != nil {
		var refusal *housekeeping.OpenError
		if errors.As(err, &refusal) {
			return nil, rpc.Refused(refusal.Text, "running_"+strconv.Itoa(refusal.Status), "")
		}
		return nil, err
	}
	r.returnPort(id, int(port), conn, dial)
	return map[string]any{"accepted": true}, nil
}
