package housekeeping

import (
	"context"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// The states of a running thing.
const (
	RunningLeft  = "left_over" // to be ended at StopsAt
	RunningInUse = "in_use"
	RunningAsked = "asked"   // the person asked for it: only their Stop ends it
	RunningTab   = "web_tab" // its address is open in a web tab
)

// Row is one running thing an agent started, as running.list gives it and a runner's heartbeat carries it.
type Row struct {
	ID        string      `json:"id"`    // the process at its top and when that began, on its machine
	Agent     string      `json:"agent"` // "" for a simulator several agents may have booted
	Kind      string      `json:"kind"`  // server, simulator or app
	Name      string      `json:"name"`
	Folder    string      `json:"folder,omitempty"`
	Ports     []int       `json:"ports,omitempty"`
	Listeners *[]Listener `json:"listeners,omitempty"`
	Since     int64       `json:"since"`
	Memory    int64       `json:"memory"`
	State     string      `json:"state"`
	Reason    string      `json:"reason,omitempty"`
	StopsAt   int64       `json:"stops_at,omitempty"`
}

// Listener is one address and TCP port the process tree listens on.
type Listener struct {
	Address string `json:"address"`
	Port    int    `json:"port"`
}

// Stopped is what a Stop says of one thing.
type Stopped struct {
	ID      string `json:"id"`
	Stopped bool   `json:"stopped"`
	Said    string `json:"said,omitempty"`
}

// ID is the thing's name on its machine: the same while its top process lives.
func (t Thing) ID() string {
	return strconv.Itoa(t.Procs[0].PID) + "." + strconv.FormatInt(t.Procs[0].Start, 10)
}

// Rows is what runs, as the last sweep saw it.
func (o *Orphans) Rows() []Row {
	o.rowsMu.Lock()
	defer o.rowsMu.Unlock()
	return slices.Clone(o.rows)
}

// Stop ends the things ids name, whatever their state: a person asked. It says of each whether it ended. They are ended together,
// as a runner's answer is waited for only so long.
func (o *Orphans) Stop(ids []string, now int64) ([]Stopped, error) {
	things, err := o.look(now)
	if err != nil {
		return nil, err
	}
	out := make([]Stopped, len(ids))
	var ending sync.WaitGroup
	for n, id := range ids {
		out[n] = Stopped{ID: id}
		i := slices.IndexFunc(things, func(t Thing) bool { return t.ID() == id })
		if i < 0 {
			out[n].Said = "it is not running"
			continue
		}
		ending.Add(1)
		go func() {
			defer ending.Done()
			if err := o.kill(things[i]); err != nil {
				out[n].Said = err.Error()
				return
			}
			out[n].Stopped = true
		}()
	}
	ending.Wait()
	o.rowsMu.Lock()
	defer o.rowsMu.Unlock()
	o.rows = slices.DeleteFunc(o.rows, func(r Row) bool {
		return slices.ContainsFunc(out, func(s Stopped) bool { return s.Stopped && s.ID == r.ID })
	})
	return out, nil
}

// keepRows makes the rows of things; o.mu is held.
func (o *Orphans) keepRows(things []Thing, now int64) {
	folders := map[string]string{}
	rows := make([]Row, 0, len(things))
	for _, t := range things {
		top, id := t.Procs[0], t.ID()
		folder, ok := o.folders[id]
		if !ok {
			folder = o.cwd(top.PID)
		}
		folders[id] = folder
		r := Row{ID: id, Agent: t.Agent, Kind: "app", Name: shortName(top.Cmd), Folder: folder, Ports: t.Ports, Listeners: t.Listeners, Since: top.Start,
			Memory: t.Memory(), State: RunningInUse}
		switch name := program(top); {
		case name == "launchd_sim":
			r.Kind, r.Name = "simulator", "iOS Simulator"
		case device(top):
			r.Kind, r.Name = "simulator", "Android emulator"
		case len(t.Ports) > 0:
			r.Kind = "server"
		}
		switch {
		case t.Asked != "":
			r.State, r.Reason = RunningAsked, t.Asked
		case t.Tab:
			r.State = RunningTab
		case t.StopAt != 0:
			r.State, r.StopsAt = RunningLeft, max(t.StopAt, now)
		}
		rows = append(rows, r)
	}
	o.folders = folders
	o.rowsMu.Lock()
	defer o.rowsMu.Unlock()
	o.rows = rows
}

// shortName is a command as a row names it: its program, and what it was given to run.
func shortName(command string) string {
	fields := strings.Fields(command)
	if len(fields) == 0 {
		return ""
	}
	name := filepath.Base(fields[0])
	for _, f := range fields[1:] {
		if !strings.HasPrefix(f, "-") {
			return name + " " + filepath.Base(f)
		}
	}
	return name
}

// cwd is a process's working directory, "" when it cannot be read.
func (o *Orphans) cwd(pid int) string {
	if o.Cwd != nil {
		return o.Cwd(pid)
	}
	dir, _ := orphanRead(o.Done, func(ctx context.Context) (string, error) { return lsofCwd(ctx, pid), nil })
	return dir
}
