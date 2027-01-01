package loginpath

import (
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

// Handler applies a local owner's login PATH and schedules discovery after the reply.
func Handler(refresh func()) func(*rpc.Conn, map[string]any) (any, error) {
	return func(conn *rpc.Conn, params map[string]any) (any, error) {
		value, _ := params["path"].(string)
		changed, err := paths.MergeLoginPath(value)
		if err != nil {
			return nil, rpc.BadRequestError("invalid login path", "path", rpc.InvalidParams)
		}
		if changed {
			follow := func() { go refresh() }
			conn.AfterReply(follow)
			conn.IfUnsent(follow)
		}
		return map[string]any{"changed": changed}, nil
	}
}
