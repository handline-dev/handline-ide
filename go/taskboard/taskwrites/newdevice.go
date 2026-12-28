package taskwrites

import (
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// callerNode is the node id of the machine the caller gives a task from, task.new's This device: a paired Mac's own node, the main
// computer for the owner at it, and for an agent the machine its session runs on.
func callerNode(c *rpc.Conn, home string) (string, error) {
	q := c.Server().DB
	switch c.Caller.Kind {
	case "device":
		dev, _ := c.Caller.Info["device"].(string)
		node, err := team.NodeOfDevice(q, dev)
		if err == nil && node == "" {
			return "", refusal("this device runs no work: it is not a Mac or a server of the team")
		}
		return node, err
	case "agent":
		node, err := team.SessionNodeOf(q, c.Caller.Key)
		if err != nil || node != "" {
			return node, err
		}
	}
	return joined.NodeIDOf(home), nil
}
