package sim

import (
	"context"
	"encoding/binary"
	"errors"
	"io"
	"math"
	"net"
	"net/http"
	"sync"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

// hidStream is the companion's hid call: a gRPC stream of touch events over its unix socket, sent as one HTTP/2 request that stays open.
type hidStream struct {
	body   *io.PipeWriter
	cancel context.CancelFunc
	mu     sync.Mutex
	err    error
}

// dialHID opens the stream; it fails when nothing listens on sock yet.
func dialHID(sock string) (*hidStream, error) {
	dialer := net.Dialer{Timeout: time.Second}
	c, err := dialer.DialContext(context.Background(), "unix", sock)
	if err != nil {
		return nil, err
	}
	var protocols http.Protocols
	protocols.SetUnencryptedHTTP2(true)
	tr := &http.Transport{Protocols: &protocols, DialContext: func(context.Context, string, string) (net.Conn, error) { return c, nil }}
	pr, pw := io.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, "POST", "http://companion/idb.CompanionService/hid", pr)
	if err != nil {
		cancel()
		c.Close()
		return nil, err
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")
	h := &hidStream{body: pw, cancel: cancel}
	go func() {
		resp, err := tr.RoundTrip(req) // the answer comes when the stream is ended
		if err == nil {
			_, _ = io.Copy(io.Discard, resp.Body)
			resp.Body.Close()
		}
		h.mu.Lock()
		h.err = errors.Join(err, errors.New("the companion ended the touch stream"))
		h.mu.Unlock()
		pw.CloseWithError(h.err)
		c.Close()
	}()
	return h, nil
}

// send is one gRPC message: a zero byte, the length and the message.
func (h *hidStream) send(msg []byte) error {
	h.mu.Lock()
	err := h.err
	h.mu.Unlock()
	if err != nil {
		return err
	}
	framed := make([]byte, 5, 5+len(msg))
	binary.BigEndian.PutUint32(framed[1:], uint32(len(msg)))
	_, err = h.body.Write(append(framed, msg...))
	return err
}

func (h *hidStream) close() {
	_ = h.body.Close()
	h.cancel()
}

// hidDelay is idb.HIDEvent{delay: {duration}}, which the companion answers by doing nothing for that many seconds.
func hidDelay(seconds float64) []byte {
	var delay []byte
	delay = protowire.AppendTag(delay, 1, protowire.Fixed64Type)
	delay = protowire.AppendFixed64(delay, math.Float64bits(seconds))
	out := protowire.AppendTag(nil, 3, protowire.BytesType)
	return protowire.AppendBytes(out, delay)
}

// hidTouch is idb.HIDEvent{press: {action: {touch: {point: {x, y}}}, direction: dir}}.
func hidTouch(x, y float64, dir byte) []byte {
	var point []byte
	point = protowire.AppendTag(point, 1, protowire.Fixed64Type)
	point = protowire.AppendFixed64(point, math.Float64bits(x))
	point = protowire.AppendTag(point, 2, protowire.Fixed64Type)
	point = protowire.AppendFixed64(point, math.Float64bits(y))
	field := func(inner []byte) []byte { // message field 1 of each level
		out := protowire.AppendTag(nil, 1, protowire.BytesType)
		return protowire.AppendBytes(out, inner)
	}
	press := field(field(field(point))) // action.touch.point
	press = protowire.AppendTag(press, 2, protowire.VarintType)
	press = protowire.AppendVarint(press, uint64(dir))
	return field(press)
}
