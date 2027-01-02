package housekeeping

import (
	"context"
	"net"
	"strconv"
	"time"

	"github.com/handline/handline/go/scheduler/procload"
)

// OpenError is the pre-upgrade HTTP status for a recorded-server refusal.
type OpenError struct {
	Status int
	Text   string
}

func (e *OpenError) Error() string { return e.Text }

type networkRead struct {
	started time.Time
	done    chan struct{}
	sockets []procload.Listener
	rows    []procload.Raw
	err     error
}

// networkAfter shares an in-flight read only when it began after this connection's boundary.
func (o *Orphans) networkAfter(ctx context.Context, after time.Time) ([]procload.Listener, []procload.Raw, error) {
	o.freshMu.Lock()
	read := o.fresh
	if read == nil || !read.started.After(after) {
		read = &networkRead{started: time.Now(), done: make(chan struct{})}
		o.fresh = read
		go func() {
			bounded, cancel := context.WithTimeout(context.Background(), procload.FreshTimeout)
			defer cancel()
			reader := o.ReadNetwork
			if reader == nil {
				reader = procload.FreshNetwork
			}
			read.sockets, read.rows, read.err = reader(bounded)
			o.freshMu.Lock()
			if o.fresh == read {
				o.fresh = nil
			}
			close(read.done)
			o.freshMu.Unlock()
		}()
	}
	o.freshMu.Unlock()
	select {
	case <-ctx.Done():
		return nil, nil, ctx.Err()
	case <-read.done:
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		return read.sockets, read.rows, read.err
	}
}

// OpenServer dials only the recorded tree's selected listener, rechecking after connect.
func (o *Orphans) OpenServer(ctx context.Context, id, address string, port int) (net.Conn, error) {
	ip := net.ParseIP(address)
	if ip == nil || ip.IsLinkLocalUnicast() || port < 1 || port > 65535 || id == "" {
		return nil, &OpenError{400, "invalid running server address"}
	}
	ctx, cancel := context.WithTimeout(ctx, procload.FreshTimeout)
	defer cancel()
	procs, ok := o.Processes()
	if !ok {
		return nil, &OpenError{503, "process sample is unavailable"}
	}
	var tree []procload.Proc
	for _, members := range o.trees(procs) {
		if (Thing{Procs: members}).ID() == id {
			agents, _, err := o.owners(members)
			if err != nil {
				return nil, &OpenError{503, "process ownership is unavailable"}
			}
			if len(agents) != 0 {
				tree = members
			}
			break
		}
	}
	if len(tree) == 0 {
		return nil, &OpenError{410, "running server is gone"}
	}
	before := time.Now()
	sockets, rows, err := o.networkAfter(ctx, before)
	if err != nil {
		return nil, &OpenError{503, "socket check failed"}
	}
	if !ownsListener(tree, rows, sockets, ip, port) {
		return nil, &OpenError{410, "listener is gone"}
	}
	target := ip
	if ip.IsUnspecified() {
		if ip.To4() != nil {
			target = net.ParseIP("127.0.0.1")
		} else {
			target = net.ParseIP("::1")
		}
	}
	dialer := net.Dialer{LocalAddr: &net.TCPAddr{IP: target}}
	conn, err := dialer.DialContext(ctx, "tcp", net.JoinHostPort(target.String(), strconv.Itoa(port)))
	if err != nil {
		return nil, &OpenError{502, "server did not answer"}
	}
	connected := time.Now()
	sockets, rows, err = o.networkAfter(ctx, connected)
	if err != nil {
		conn.Close()
		return nil, &OpenError{503, "socket check failed"}
	}
	if !ownsListener(tree, rows, sockets, ip, port) || foreignListener(tree, rows, sockets, ip, target, port) {
		conn.Close()
		return nil, &OpenError{409, "listener changed or another program may answer"}
	}
	return conn, nil
}

func treeMembers(tree []procload.Proc, rows []procload.Raw) map[int]bool {
	fresh := make(map[int]procload.Raw, len(rows))
	for _, row := range rows {
		fresh[row.PID] = row
	}
	if len(tree) == 0 {
		return nil
	}
	top, ok := fresh[tree[0].PID]
	if !ok || top.Start != tree[0].Start {
		return nil
	}
	members := map[int]bool{top.PID: true}
	for _, row := range rows {
		current := row
		for depth := 0; depth < 64 && current.PID > 1; depth++ {
			if members[current.PID] {
				members[row.PID] = true
				break
			}
			parent, ok := fresh[current.PPID]
			if !ok || parent.PID == current.PID {
				break
			}
			current = parent
		}
	}
	return members
}

func ownsListener(tree []procload.Proc, rows []procload.Raw, sockets []procload.Listener, ip net.IP, port int) bool {
	members := treeMembers(tree, rows)
	for _, socket := range sockets {
		if socket.Port == port && members[socket.PID] && ip.Equal(net.ParseIP(socket.Addr)) {
			return true
		}
	}
	return false
}

func foreignListener(tree []procload.Proc, rows []procload.Raw, sockets []procload.Listener, selected, dialled net.IP, port int) bool {
	members := treeMembers(tree, rows)
	for _, socket := range sockets {
		if socket.Port != port || members[socket.PID] {
			continue
		}
		address := net.ParseIP(socket.Addr)
		if address == nil {
			continue
		}
		if address.Equal(selected) || selected.IsUnspecified() && address.Equal(dialled) {
			return true
		}
	}
	return false
}
