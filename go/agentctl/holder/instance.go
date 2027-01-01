package holder

// A socket names a place; an instance names the one holder process serving there. A writer that must know later whether its line may
// still arrive asks the instance first (Identify, or Attach for a reader), writes to that instance only (WriteTo), and asks whether it
// still serves (Serves). A holder from before these requests closes the connection on them and takes nothing; Connect tells such a
// holder from one that only failed to answer.

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"syscall"
	"time"
)

var (
	// ErrReplaced: another instance serves the socket; the line was not written.
	ErrReplaced = errors.New("another holder serves this session now")
	// ErrUnsettled: the request was sent and no answer came back, so it may or may not have been taken.
	ErrUnsettled = errors.New("no answer from the holder: it may or may not have taken the request")
)

// errSilent: the connection closed on Attach before any byte.
var errSilent = errors.New("the connection closed with no answer")

// noInstance is a relay's answer to Attach for a holder from before Attach on its device.
type noInstance struct{}

func (noInstance) Error() string { return "the holder told no instance" }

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

// Connect is Attach, or a plain reader where the holder is proven to be from before Attach (legacy), which takes a plain Write only. Any
// other failed Attach proves nothing about the holder and gives no reader.
//
// The proof is a relay saying so, or on this device the holder closing on Attach without a byte and then still serving as the same
// process: a holder that is ending has closed its listener, and another at the name has another process. The pid of this program
// is a relay's, which closes that way when its runner is away.
func Connect(ctx context.Context, socket string, from int64) (r *Reader, legacy bool, err error) {
	before := pidOf(socket)
	r, err = attachTo(ctx, socket, from)
	switch {
	case err == nil:
		return r, false, nil
	case errors.As(err, new(noInstance)): // a relay's word for its runner's holder, whose records follow on this connection
		return r, true, nil
	case !errors.Is(err, errSilent) || before == 0 || before == os.Getpid():
		return nil, false, err
	}
	old, openErr := Open(ctx, socket, from)
	if openErr != nil {
		return nil, false, err
	}
	if pidOf(socket) != before || syscall.Kill(before, 0) != nil {
		old.Close()
		return nil, false, err
	}
	return old, true, nil
}

// Attach is Open for a reader that must know the instance before any record: Instance is set on return.
func Attach(ctx context.Context, socket string, from int64) (*Reader, error) {
	r, err := attachTo(ctx, socket, from)
	if err != nil {
		if r != nil {
			r.Close()
		}
		return nil, err
	}
	return r, nil
}

// attachTo is Attach that returns the reader still open beside a noInstance answer.
func attachTo(ctx context.Context, socket string, from int64) (*Reader, error) {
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
		if !errors.As(err, new(noInstance)) {
			c.Close()
			r = nil
		}
		return r, fmt.Errorf("attach to %s: %w", socket, err)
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
	if len(line) == 0 && errors.Is(err, io.EOF) {
		return errSilent
	}
	if err != nil {
		return err
	}
	var hello Record
	if err := json.Unmarshal(line, &hello); err != nil {
		return err
	}
	if hello.Holder != attached {
		return errors.New("the holder told no instance")
	}
	r.instance, r.node = hello.ID, hello.Node
	if err := r.c.SetDeadline(time.Time{}); err != nil {
		return err
	}
	if hello.ID == "" {
		return noInstance{}
	}
	return nil
}

// Hello is the line that answers Attach, for one that serves this protocol. A relay names the node its holder runs on, and says an
// empty instance for a holder it knows to be from before Attach.
func Hello(instance, node string) []byte {
	b, _ := json.Marshal(Record{Holder: attached, ID: instance, Node: node})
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
