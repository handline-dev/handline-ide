package rpc

import (
	"context"
	"database/sql"
	"sync"
	"testing"
	"time"

	"github.com/handline/handline/go/kit/storetest"
)

// A write let in before the gate is held keeps running, and Drain waits until it has committed and answered; one after the hold is
// refused, two servers sharing the gate count together, and a drain that runs out of time says so.
func TestDrainWaitsForAWriteLetInBeforeTheHold(t *testing.T) {
	db, ran := storetest.Open(t), new(int)
	gate := &WriteGate{}
	srv, other := writeServer(t, db, ran, nil), writeServer(t, db, ran, nil)
	srv.Gate, other.Gate = gate, gate
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	let := func() { once.Do(func() { close(release) }) }
	srv.Register("test.slow", Method{Role: "member", Write: true, Waits: true, Handler: func(c *Conn, _ map[string]any) (any, error) {
		close(entered)
		<-release
		return c.Effect(func(*sql.Tx) (map[string]any, error) { return map[string]any{"done": true}, nil })
	}})
	c := connect(t, srv, `{"client":"t","protocol":1,"key":"k"}`)
	t.Cleanup(let) // after the connection's own, so it runs first: a failed check does not leave the write waiting
	c.c.SetDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.c.Write([]byte(`{"jsonrpc":"2.0","id":2,"method":"test.slow","params":{"request_id":"s1"}}` + "\n")); err != nil {
		t.Fatal(err)
	}
	<-entered
	gate.Hold(Refused("moving", "master", ""))
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := gate.Drain(short); err == nil {
		t.Fatal("the drain ended while the write let in still ran")
	}
	o := connect(t, other, `{"client":"t","protocol":1,"key":"k"}`)
	if r := o.raw(t, `{"jsonrpc":"2.0","id":3,"method":"test.effect","params":{"request_id":"e1"}}`); r["error"] == nil {
		t.Fatalf("a write after the hold on the other server: %v", r)
	}
	drained := make(chan error, 1)
	go func() { drained <- gate.Drain(context.Background()) }()
	select {
	case err := <-drained:
		t.Fatalf("drained before the write committed: %v", err)
	case <-time.After(50 * time.Millisecond):
	}
	let()
	if err := <-drained; err != nil {
		t.Fatal(err)
	}
	var kept int
	if err := db.QueryRow("SELECT COUNT(*) FROM rpc_replies WHERE request_id = 's1'").Scan(&kept); err != nil || kept != 1 {
		t.Fatalf("the write drained was not committed: %d %v", kept, err)
	}
	if r := c.read(t); r["result"].(map[string]any)["done"] != true {
		t.Fatalf("the write let in before the hold: %v", r)
	}
	gate.Hold(nil)
	if r := o.raw(t, `{"jsonrpc":"2.0","id":4,"method":"test.effect","params":{"request_id":"e2"}}`); r["result"] == nil {
		t.Fatalf("a write after the hold was lifted: %v", r)
	}
}
