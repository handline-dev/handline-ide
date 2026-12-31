package holder

// A socket names a place; an instance names the one holder process serving there. A writer that must know later whether its line may
// still arrive asks the instance first (Identify, or Attach for a reader), writes to that instance only (WriteTo), and asks whether it
// still serves (Serves). A holder from before these requests closes the connection on them and takes nothing.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"slices"
	"time"
)

var (
	// ErrReplaced: another instance serves the socket; the line was not written.
	ErrReplaced = errors.New("another holder serves this session now")
	// ErrUnsettled: the request was sent and no answer came back, so it may or may not have been taken.
	ErrUnsettled = errors.New("no answer from the holder: it may or may not have taken the request")
)

// boundKept is how many bound lines are remembered, so that one asked again is not written again. Each line is unique by its uuid or
// request id.
const boundKept = 256

// attached is the Holder of the line that answers Attach, before any record.
const attached = "attached"

// attachWait bounds the answer to Attach when ctx sets no earlier end.
const attachWait = 10 * time.Second

// Identify is the instance serving at socket. A relayed holder answers it only while its runner can be asked.
func Identify(socket string) (string, error) {
	rep, err := ask(socket, Request{Identify: true})
	if err == nil && rep.ID == "" {
		err = errors.New("the holder told no instance")
	}
	return rep.ID, err
}

// WriteTo gives line to the CLI of the holder instance, which checks that it is that instance on the connection that carries the
// line. ErrReplaced and any error that is not ErrUnsettled mean this call wrote nothing; they say nothing of an earlier call whose
// answer was lost. The instance writes a line once, so after ErrUnsettled the same call may be made again.
func WriteTo(socket, instance string, line []byte) error {
	_, err := ask(socket, Request{Bound: &BoundWrite{Instance: instance, Line: string(line)}})
	return err
}

// ServesHere says whether instance still serves at the socket of a holder on this device. False with no error is proof that it ended
// or was replaced; an error says nothing about it, as from a live holder too old to say its instance. Never ask it of a runner's
// holder: its socket here is gone while the runner is away, so whoever keeps an instance keeps its runner too, for chatrelay.Serves.
func ServesHere(socket, instance string) (bool, error) {
	now, err := Identify(socket)
	switch {
	case err == nil:
		return now == instance, nil
	case !Alive(socket):
		return false, nil
	}
	return false, err
}

// Attach is Open for a reader that must know the instance before any record: Instance is set on return.
func Attach(ctx context.Context, socket string, from int64) (*Reader, error) {
	var d net.Dialer
	c, err := d.DialContext(ctx, "unix", socket)
	if err != nil {
		return nil, err
	}
	until := time.Now().Add(attachWait)
	if end, ok := ctx.Deadline(); ok && end.Before(until) {
		until = end
	}
	r := &Reader{c: c, br: bufio.NewReader(c)}
	if err := r.attach(from, until); err != nil {
		c.Close()
		return nil, fmt.Errorf("attach to %s: %w", socket, err)
	}
	return r, nil
}

func (r *Reader) attach(from int64, until time.Time) error {
	if err := r.c.SetDeadline(until); err != nil {
		return err
	}
	if err := send(r.c, Request{Attach: &from}); err != nil {
		return err
	}
	line, err := r.br.ReadBytes('\n')
	if err != nil {
		return err
	}
	var hello Record
	if err := json.Unmarshal(line, &hello); err != nil {
		return err
	}
	if hello.Holder != attached || hello.ID == "" {
		return errors.New("the holder told no instance")
	}
	r.instance = hello.ID
	return r.c.SetDeadline(time.Time{})
}

// Hello is the line that answers Attach, for one that serves this protocol.
func Hello(instance string) []byte {
	b, _ := json.Marshal(Record{Holder: attached, ID: instance})
	return append(b, '\n')
}

// writeOnce is write unless line was written by it before; one asked while its first write still waits on the CLI waits behind it.
func (h *holder) writeOnce(line []byte) error {
	h.writeMu.Lock()
	defer h.writeMu.Unlock()
	sum := sha256.Sum256(line)
	if slices.Contains(h.bound, sum) {
		return nil
	}
	if err := h.put(line); err != nil {
		return err
	}
	h.bound = append(h.bound, sum)
	if len(h.bound) > boundKept {
		h.bound = h.bound[1:]
	}
	return nil
}
