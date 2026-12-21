package proposalwrites

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestAHangTheOwnerAllowsIsMadeByItsAgentWhereThereIsRoomThen(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	layout, err := os.ReadFile("../office/testdata/roomy4.json")
	if err != nil {
		t.Fatal(err)
	}
	var w string
	if err := r.db.QueryRow("SELECT 'w' || id FROM workspaces WHERE name = 'alice'").Scan(&w); err != nil {
		t.Fatal(err)
	}
	if m := r.call("office.offer", fmt.Sprintf(`{"workspace":%q,"layout":%s,"request_id":"o1"}`, w, layout)); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	me := r.who("alice")
	hang := func(rid, url string) map[string]any {
		return r.callAs("alice", "office.change", fmt.Sprintf(
			`{"workspace":%q,"base":%d,"ops":[{"op":"hang","pin":{"kind":"link","ref":%q}}],"said":"our site","request_id":%q}`, w, version(t, r), url, rid))
	}
	ask := func(rid, url string) (int64, map[string]any) {
		t.Helper()
		res, _ := hang(rid, url)["result"].(map[string]any)
		n, ok := res["proposal"].(float64)
		if !ok || res["change"] != nil {
			t.Fatalf("not asked: %v", res)
		}
		return int64(n), r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
	}

	n, v := ask("h1", "https://example.com/a")
	shown, _ := v["hang"].(map[string]any)
	if v["title"] != "Hang in alice" || v["requested_by"] != me || v["diff"] != "link: https://example.com/a" || v["reason"] != "our site" ||
		shown["ref"] != "https://example.com/a" || shown["workspace"] != w {
		t.Fatalf("the card: %v", v)
	}
	if m := hang("h2", "https://example.com/a"); !strings.Contains(fmt.Sprint(m["error"]), "asks the owner for this already") {
		t.Fatalf("asked twice: %v", m)
	}
	denied, d := ask("h3", "https://example.com/b")
	if version(t, r) != 0 {
		t.Fatal("the office changed before the owner answered")
	}
	if m := r.decide(n, "approve", fmt.Sprint(v["subject"]), "d1"); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	if m := r.decide(denied, "reject", fmt.Sprint(d["subject"]), "d2"); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	var by, ops string
	if err := r.db.QueryRow("SELECT by, ops FROM office_changes").Scan(&by, &ops); err != nil {
		t.Fatal(err)
	}
	if by != me || !strings.Contains(ops, "example.com/a") || version(t, r) != 1 {
		t.Fatalf("hung by %s: %s", by, ops)
	}

	n, v = ask("h4", "https://example.com/c")
	if _, err := r.db.Exec(`UPDATE office_layouts SET layout = json_set(layout, '$.fixed_solid', json('[{"x0":0,"z0":0,"x1":99,"z1":99}]'))`); err != nil {
		t.Fatal(err)
	}
	m := r.decide(n, "approve", fmt.Sprint(v["subject"]), "d3")
	if !strings.Contains(fmt.Sprint(m["error"]), "no free place") {
		t.Fatalf("allowed with no room left: %v", m)
	}
	if v := r.e.ProposalView(fmt.Sprintf("%08x", n)); v["state"] != "open" || !strings.Contains(fmt.Sprint(v["error"]), "no free place") {
		t.Fatalf("it waits for the owner again: %v", v)
	}
}

func TestAHangCardIsForTheVeryFileItWasAskedFor(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	layout, err := os.ReadFile("../office/testdata/roomy4.json")
	if err != nil {
		t.Fatal(err)
	}
	var w string
	if err := r.db.QueryRow("SELECT 'w' || id FROM workspaces WHERE name = 'alice'").Scan(&w); err != nil {
		t.Fatal(err)
	}
	if m := r.call("office.offer", fmt.Sprintf(`{"workspace":%q,"layout":%s,"request_id":"o1"}`, w, layout)); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	file := filepath.Join(paths.AgentDir(r.home, r.who("alice")), "notes.txt")
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}
	hang := func(rid string) map[string]any {
		return r.callAs("alice", "office.change", fmt.Sprintf(
			`{"workspace":%q,"base":0,"ops":[{"op":"hang","pin":{"kind":"file","ref":%q,"title":"Logo"}}],"request_id":%q}`, w, file, rid))
	}
	res, _ := hang("f1")["result"].(map[string]any)
	n, _ := res["proposal"].(float64)
	v := r.e.ProposalView(fmt.Sprintf("%08x", int64(n)))
	if v["diff"] != "file: notes.txt\ntitle: Logo" {
		t.Fatalf("the card: %v", v)
	}
	if m := hang("f2"); !strings.Contains(fmt.Sprint(m["error"]), "asks the owner for this already") {
		t.Fatalf("the same file asked twice: %v", m)
	}
	kept, _ := filepath.Glob(filepath.Join(r.home, "attachments", "*.txt"))
	if len(kept) != 1 {
		t.Fatalf("a refused ask keeps no file: %v", kept)
	}
	if err := os.WriteFile(kept[0], []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if m := r.decide(int64(n), "approve", fmt.Sprint(v["subject"]), "d1"); !strings.Contains(fmt.Sprint(m["error"]), "not the one that was asked for") {
		t.Fatalf("another file hung: %v", m)
	}
}

func version(t *testing.T, r *rig) int {
	t.Helper()
	var v int
	if err := r.db.QueryRow("SELECT COALESCE(MAX(version), 0) FROM office_layouts").Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}
