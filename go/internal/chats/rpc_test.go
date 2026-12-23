package chats

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/protocol/rpc"
)

type remote struct {
	op string
	p  map[string]any
}

func (r *remote) Project(op string, p map[string]any, _ time.Duration) (map[string]any, error) {
	r.op, r.p = op, p
	return map[string]any{"hits": []map[string]any{}}, nil
}
func (r *remote) Name() string { return "other" }

func TestHandlerServesHereAndSendsAnotherMachineTheCall(t *testing.T) {
	roots, dir := rootsIn(t)
	folder := t.TempDir()
	claudeChat(t, filepath.Join(dir, "claude"), "hhhhhhhh-here", folder, "cli")
	away := &remote{}
	env := Env{Roots: func() Roots { return roots }, Self: "me", Now: time.Now,
		Machine: func(node string) (projectdir.Remote, error) { return away, nil }}

	got, err := env.Handler("chats.list")(nil, map[string]any{"machine": "me"})
	if err != nil || len(got.(map[string]any)["chats"].([]map[string]any)) != 1 {
		t.Fatalf("list here = %v, %v", got, err)
	}
	if _, err := env.Handler("chats.search")(nil, map[string]any{"machine": "other", "words": []any{"x"}, "folder": "/f"}); err != nil {
		t.Fatal(err)
	}
	if away.op != RemoteOp || away.p["method"] != "chats.search" || away.p["folder"] != "/f" || away.p["machine"] != nil {
		t.Errorf("the other machine was sent %q %v", away.op, away.p)
	}
}

func TestServeRefusesBadParams(t *testing.T) {
	roots, _ := rootsIn(t)
	for name, c := range map[string]struct {
		method string
		p      map[string]any
	}{
		"no words":   {"chats.search", map[string]any{"words": []any{}}},
		"empty word": {"chats.search", map[string]any{"words": []any{""}}},
		"no such id": {"chats.read", map[string]any{"id": "zzzzzzzz"}},
		"page zero":  {"chats.read", map[string]any{"id": "zzzzzzzz", "page": float64(0)}},
		"unknown":    {"chats.write", map[string]any{}},
		"bad since":  {"chats.list", map[string]any{"since_days": "30"}},
	} {
		_, err := Serve(c.method, c.p, roots, time.Now())
		var e *rpc.Error
		if !errors.As(err, &e) || e.Code != "bad_request" {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
