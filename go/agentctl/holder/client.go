package holder

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"time"
)

// Reader is one connection reading a holder's records.
type Reader struct {
	c        net.Conn
	br       *bufio.Reader
	instance string
	node     string
}

// Open connects to the holder at socket and asks for the records after seq from.
func Open(ctx context.Context, socket string, from int64) (*Reader, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	if err := send(c, Request{Read: &from}); err != nil {
		c.Close()
		return nil, err
	}
	return &Reader{c: c, br: bufio.NewReader(c)}, nil
}

// Next is the next record; an error means the connection is gone (the holder ended, or another reader took its place).
func (r *Reader) Next() (Record, error) {
	line, err := r.br.ReadBytes('\n')
	if err != nil {
		return Record{}, err
	}
	var rec Record
	if err := json.Unmarshal(line, &rec); err != nil {
		return Record{}, err
	}
	if rec.ID != "" {
		r.instance = rec.ID
	}
	return rec, nil
}

// Instance identifies the holder that produced records read on this connection.
func (r *Reader) Instance() string { return r.instance }

// Node is the device the holder runs on, as a relay said when it was attached to; "" for a holder on this device.
func (r *Reader) Node() string { return r.node }

// Ack lets the holder drop every record up to seq.
func (r *Reader) Ack(seq int64) error { return send(r.c, Request{Ack: seq}) }

func (r *Reader) Close() error { return r.c.Close() }

// Write gives the CLI one line on its stdin.
func Write(socket string, line []byte) error {
	s := string(line)
	_, err := ask(socket, Request{Write: &s})
	return err
}

// CloseInput ends the CLI's stdin: it finishes its turn and exits.
func CloseInput(socket string) error {
	_, err := ask(socket, Request{Close: true})
	return err
}

// ask sends one request and takes its reply. Once the request is sent, a reply that does not come is ErrUnsettled.
func ask(socket string, req Request) (Reply, error) {
	var rep Reply
	c, err := net.DialTimeout("unix", socket, 5*time.Second)
	if err != nil {
		return rep, err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(10 * time.Second))
	if err := send(c, req); err != nil { // a holder acts on a whole line only
		return rep, err
	}
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err == nil {
		err = json.Unmarshal(line, &rep)
	}
	switch {
	case err != nil:
		return rep, fmt.Errorf("%w: %w", ErrUnsettled, err)
	case rep.Replaced:
		return rep, ErrReplaced
	case rep.Unsettled:
		return rep, fmt.Errorf("%w: %s", ErrUnsettled, rep.Err)
	case rep.Err != "":
		return rep, errors.New(rep.Err)
	}
	return rep, nil
}

func send(c net.Conn, req Request) error {
	b, err := json.Marshal(req)
	if err != nil {
		return err
	}
	_, err = c.Write(append(b, '\n'))
	return err
}
