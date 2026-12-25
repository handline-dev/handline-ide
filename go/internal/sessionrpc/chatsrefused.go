package sessionrpc

import "github.com/handline/handline/go/protocol/rpc"

// chatsRefused is why the caller of c may not read the chats kept on machine, nil when it may or no refusal is set.
func (e *Env) chatsRefused(c *rpc.Conn, machine string) error {
	if e.ChatsRefusal == nil {
		return nil
	}
	return e.ChatsRefusal(c, machine)
}
