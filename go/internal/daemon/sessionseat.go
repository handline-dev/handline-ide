package daemon

import "github.com/handline/handline/go/taskboard/requestref"

// sessionSeat is the seat of agent whose session caller acts in (requestref.SessionSeat). A seat it must make is a write, so it is made
// inside the master's write hold, and refused while the hold is on.
func (d *Daemon) sessionSeat(caller, agent string) (string, error) {
	if seat, err := requestref.ViewSeat(d.db, caller, agent); err != nil || seat != "" {
		return seat, err
	}
	if err := d.master.writes.Enter(); err != nil {
		return "", err
	}
	defer d.master.writes.Leave()
	return requestref.SessionSeat(d.db, caller, agent)
}
