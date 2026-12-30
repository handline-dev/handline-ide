package access

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

type founder struct{}

func (founder) AgentOf(int) string         { return "" }
func (founder) FounderKeyOK(k string) bool { return k == "founder" }
func (founder) SessionsReadable() error    { return nil }

// call serves one founder connection and returns the replies to the calls given, each {method, params}.
func call(t *testing.T, srv *rpc.Server, calls ...[2]string) []map[string]any {
	t.Helper()
	cl, sv := net.Pipe()
	done := make(chan struct{})
	go func() { srv.Serve(rpc.NewLineTransport(sv), 0); sv.Close(); close(done) }()
	defer func() { cl.Close(); <-done }()
	rd := bufio.NewReader(cl)
	cl.SetDeadline(time.Now().Add(10 * time.Second))
	lines := []string{`{"jsonrpc":"2.0","id":0,"method":"hello","params":{"client":"t","protocol":1,"key":"founder"}}`}
	for i, c := range calls {
		lines = append(lines, fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":%q,"params":%s}`, i+1, c[0], c[1]))
	}
	var out []map[string]any
	for _, line := range lines {
		cl.Write([]byte(line + "\n"))
		b, err := rd.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		json.Unmarshal(b, &m)
		out = append(out, m)
	}
	return out[1:]
}
