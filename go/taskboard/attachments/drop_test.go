package attachments

import (
	"encoding/json"
	"testing"

	"github.com/handline/handline/go/kit/drops"
	"github.com/handline/handline/go/protocol/rpc"
)

// attachment.put with destination drop hands the chunk to Drop with the window named, and keeps nothing of it as an attachment.
func TestADropGoesToDropNotTheAttachments(t *testing.T) {
	s, _, _ := testStore(t)
	var gotTerminal string
	var gotChunk drops.Chunk
	s.Drop = func(_ *rpc.Conn, terminal string, in drops.Chunk) (map[string]any, error) {
		gotTerminal, gotChunk = terminal, in
		return map[string]any{"path": "/kept/a.p8"}, nil
	}
	p := map[string]any{"name": "a.p8", "mime": "application/octet-stream", "bytes": json.Number("3"), "data": "a2V5", "destination": "drop", "terminal": "n1:%7"}
	got, err := s.put(&rpc.Conn{}, p)
	if err != nil || got.(map[string]any)["path"] != "/kept/a.p8" || gotTerminal != "n1:%7" || gotChunk.Name != "a.p8" || string(gotChunk.Data) != "key" || gotChunk.Bytes != 3 {
		t.Fatalf("%v %v %q %+v", got, err, gotTerminal, gotChunk)
	}
	if left := s.glob("uploads", "*"); len(left) != 0 {
		t.Fatalf("a drop left an upload: %v", left)
	}
	for field, change := range map[string]map[string]any{
		"destination": {"destination": "chat"},
		"terminal":    {"terminal": nil},
		"folder":      {"folder": "0123456789abcdef"},
	} {
		q := map[string]any{}
		for k, v := range p {
			q[k] = v
		}
		for k, v := range change {
			q[k] = v
		}
		_, err := s.put(&rpc.Conn{}, q)
		wantErr(t, err, "bad_request", field, "")
	}
}
