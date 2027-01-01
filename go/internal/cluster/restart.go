package cluster

import (
	"fmt"
	"syscall"
	"time"
)

// RestartDaemon restarts only this cluster's daemon, leaving its test terminals and sessions running.
func (n *Node) RestartDaemon() error {
	if n.cmd == nil || n.cmd.Process == nil {
		return fmt.Errorf("%s is not running", n.Name)
	}
	if err := n.cmd.Process.Signal(syscall.SIGTERM); err != nil {
		return err
	}
	select {
	case <-n.exited:
	case <-time.After(StopWait):
		return fmt.Errorf("%s did not stop", n.Name)
	}
	if n.lifeline != nil {
		_ = n.lifeline.Close()
	}
	n.cmd, n.lifeline = nil, nil
	return n.start()
}
