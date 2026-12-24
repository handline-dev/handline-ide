package projectdir

import "github.com/handline/handline/go/protocol/rpc"

// seqOf takes p's seq as the master's own machine passes it (an int) or as a link decodes it (a json.Number).
func seqOf(s *stream, p map[string]any) error {
	n, ok := rpc.AsInt(p["seq"])
	if i, isInt := p["seq"].(int); isInt {
		n, ok = int64(i), true
	}
	if !ok || n != s.next {
		return refuse("seq", "seq is %d, the next piece", s.next)
	}
	s.next++
	return nil
}
