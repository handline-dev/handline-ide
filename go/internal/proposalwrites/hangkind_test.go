package proposalwrites

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/handline/handline/go/internal/office"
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

	placeOf := func(card map[string]any) office.HangPlace {
		t.Helper()
		raw, err := json.Marshal(card["hang"].(map[string]any)["place"])
		if err != nil {
			t.Fatal(err)
		}
		var place office.HangPlace
		if err := json.Unmarshal(raw, &place); err != nil || place.Stand != "screen" || place.At == nil {
			t.Fatalf("missing screen place: %s (%v)", raw, err)
		}
		return place
	}
	allow := func(id int64, card map[string]any, place office.HangPlace, request string) map[string]any {
		t.Helper()
		raw, err := json.Marshal(place)
		if err != nil {
			t.Fatal(err)
		}
		return r.call("proposal.decide", fmt.Sprintf(
			`{"proposal":%d,"decision":"approve","subject":%q,"hang_place":%s,"request_id":%q}`, id, card["subject"], raw, request))
	}

	n, v := ask("h1", "https://example.com/a")
	shown, _ := v["hang"].(map[string]any)
	if v["title"] != "Show https://example.com/a in Town" || v["requested_by"] != me || v["diff"] != "link: https://example.com/a" || v["reason"] != "our site" ||
		shown["ref"] != "https://example.com/a" || shown["workspace"] != w {
		t.Fatalf("the card: %v", v)
	}
	if m := hang("h2", "https://example.com/a"); !strings.Contains(fmt.Sprint(m["error"]), "asks the owner for this already") {
		t.Fatalf("asked twice: %v", m)
	}
	other, d := ask("h3", "https://example.com/b")
	first := placeOf(v)
	if second := placeOf(d); *first.At != *second.At {
		t.Fatal("pending asks unexpectedly reserve places")
	}
	if version(t, r) != 0 {
		t.Fatal("the office changed before the owner answered")
	}
	bad := r.call("proposal.decide", fmt.Sprintf(
		`{"proposal":%d,"decision":"approve","subject":%q,"hang_place":{"stand":"screen","at":[null,4]},"request_id":"bad-square"}`, n, v["subject"]))
	if !strings.Contains(fmt.Sprint(bad["error"]), "hang_place") || version(t, r) != 0 {
		t.Fatalf("a null coordinate was accepted: %v", bad)
	}
	if m := allow(n, v, first, "d1"); m["result"] == nil {
		t.Fatalf("%v", m)
	}
	officeRead := r.call("office.get", fmt.Sprintf(`{"workspace":%q}`, w))
	pieces := officeRead["result"].(map[string]any)["layout"].(map[string]any)["pieces"].([]any)
	screen := pieces[len(pieces)-1].(map[string]any)
	if screen["kind"] != "screen" || fmt.Sprint(screen["shift"]) != fmt.Sprint(*first.At) {
		t.Fatalf("screen at %v, wanted square %v", screen, *first.At)
	}
	moved := allow(other, d, first, "d2")
	if gate(moved) != "proposal_changed" || version(t, r) != 1 {
		t.Fatalf("stale approval changed the office: %v", moved)
	}
	fresh := r.e.ProposalView(fmt.Sprintf("%08x", other))
	if next := placeOf(fresh); *next.At == *first.At {
		t.Fatalf("the card still shows the occupied square: %v", fresh)
	}
	var by, ops string
	if err := r.db.QueryRow("SELECT by, ops FROM office_changes").Scan(&by, &ops); err != nil {
		t.Fatal(err)
	}
	if by != me || !strings.Contains(ops, "example.com/a") || version(t, r) != 1 {
		t.Fatalf("hung by %s: %s", by, ops)
	}

	if m := r.decide(other, "approve", fmt.Sprint(d["subject"]), "d-legacy"); m["result"] == nil || version(t, r) != 2 {
		t.Fatalf("approval without a place did not hang: %v", m)
	}

	named := r.callAs("alice", "office.change", fmt.Sprintf(
		`{"workspace":%q,"base":2,"ops":[{"op":"hang","piece":"p16","pin":{"kind":"link","ref":"https://example.com/board"}}],"request_id":"board"}`, w))
	namedResult, _ := named["result"].(map[string]any)
	namedID, ok := namedResult["proposal"].(float64)
	if !ok {
		t.Fatalf("could not ask to hang on the team board: %v", named)
	}
	namedCard := r.e.ProposalView(fmt.Sprintf("%08x", int64(namedID)))
	namedHang := namedCard["hang"].(map[string]any)
	namedPlace := namedHang["place"].(*office.HangPlace)
	if namedHang["where"] != "Team board" || namedPlace.Piece != "p16" {
		t.Fatalf("the named place: %v", namedHang)
	}
	if m := r.call("office.change", fmt.Sprintf(
		`{"workspace":%q,"base":2,"ops":[{"op":"remove","piece":"p16"}],"request_id":"remove-board"}`, w)); m["result"] == nil {
		t.Fatalf("could not remove the team board: %v", m)
	}
	if m := allow(int64(namedID), namedCard, *namedPlace, "board-gone"); gate(m) != "proposal_changed" || version(t, r) != 3 {
		t.Fatalf("the named piece was gone: %v", m)
	}

	if m := r.call("office.reset", fmt.Sprintf(`{"workspace":%q,"request_id":"reset"}`, w)); m["result"] == nil {
		t.Fatalf("could not reset the office: %v", m)
	}
	resetCard := r.e.ProposalView(fmt.Sprintf("%08x", int64(namedID)))
	resetPlace := resetCard["hang"].(map[string]any)["place"].(*office.HangPlace)
	if resetPlace.Piece != namedPlace.Piece || resetPlace.Generation == namedPlace.Generation {
		t.Fatalf("the reused piece ID has no new identity: %v", resetPlace)
	}
	if m := allow(int64(namedID), namedCard, *namedPlace, "board-reused"); gate(m) != "proposal_changed" || version(t, r) != 4 {
		t.Fatalf("a reset reused the old piece ID: %v", m)
	}

	// Arrange the reset layout so the room can be filled before the last approval.
	if m := allow(int64(namedID), resetCard, *resetPlace, "board-current"); m["result"] == nil || version(t, r) != 5 {
		t.Fatalf("could not hang on the current board: %v", m)
	}

	n, v = ask("h4", "https://example.com/c")
	if _, err := r.db.Exec(`UPDATE office_layouts SET layout = json_set(layout, '$.fixed_solid', json('[{"x0":0,"z0":0,"x1":99,"z1":99}]'))`); err != nil {
		t.Fatal(err)
	}
	after := r.e.ProposalView(fmt.Sprintf("%08x", n))["hang"].(map[string]any)
	if after["place"] != nil || !strings.Contains(fmt.Sprint(after["place_error"]), "no free place for a screen") {
		t.Fatalf("the card did not explain why no place is available: %v", after)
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
