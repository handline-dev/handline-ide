package sessionrpc

import (
	"strings"

	"github.com/handline/handline/go/protocol/rpc"
)

// refusal is a refusal whose gate is read off its words.
func refusal(why string) error {
	gate := "state"
	if strings.Contains(why, TypingElsewhere) {
		gate = "terminal_lock"
	}
	return rpc.Refused(why, gate, "")
}
