package attachments

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/store"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestDiscardDraftsThroughRPC(t *testing.T) {
	files, now, database := testStore(t)
	server := rpc.NewServer(founderAuth{}, "test", store.LatestVersion(), "local", func(string, ...any) {})
	server.DB = database
	Register(server, files, func(string, string, map[string]any) error {
		t.Error("discard emitted an attachment deletion")
		return nil
	})
	member := rpc.Caller{Kind: "person", Role: "member", Key: "p1"}
	other := rpc.Caller{Kind: "person", Role: "member", Key: "p2"}
	device := rpc.Caller{Kind: "device", Role: "member", Key: member.Key, Person: member.Key, Info: map[string]any{"device": "phone"}}
	request := 0
	call := func(caller rpc.Caller, method string, params map[string]any) (map[string]any, error) {
		request++
		params["request_id"] = fmt.Sprintf("request-%d", request)
		result, err := server.Dispatch(caller, "test", "", method, params)
		if err != nil {
			return nil, err
		}
		return result.(map[string]any), nil
	}
	ok := func(caller rpc.Caller, method string, params map[string]any) map[string]any {
		t.Helper()
		result, err := call(caller, method, params)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}
	discard := func(caller rpc.Caller, discarded, kept int, drafts ...any) {
		t.Helper()
		result := ok(caller, "attachment.discard", map[string]any{"drafts": drafts})
		if result["discarded"] != discarded || result["kept"] != kept {
			t.Fatalf("discard %v: got %v, want %d discarded and %d kept", drafts, result, discarded, kept)
		}
	}
	put := func(draft string, size int) map[string]any {
		return map[string]any{"draft": draft, "name": "test.txt", "mime": "text/plain", "bytes": json.Number(strconv.Itoa(size)), "data": "YQ=="}
	}
	attachmentID := func(result map[string]any) string {
		t.Helper()
		info := result["attachment"].(map[string]any)
		if info["draft"] != nil || info["draft_person"] != nil {
			t.Fatalf("private draft in attachment: %v", info)
		}
		return info["id"].(string)
	}
	const early = "discarded-before-upload"
	_, err := call(rpc.Caller{Role: "agent"}, "attachment.discard", map[string]any{"drafts": []any{early}})
	wantErr(t, err, "refused", "", "role")
	discard(device, 0, 0, early)
	_, err = call(member, "attachment.put", put(early, 1))
	wantErr(t, err, "refused", "", "state")
	_, err = call(member, "attachment.folder", map[string]any{"name": "late", "draft": early})
	wantErr(t, err, "refused", "", "state")
	ok(other, "attachment.put", put(early, 1))

	const partial = "partially-uploaded"
	const finished = "completely-uploaded"
	const folderDraft = "folder-with-upload"
	const sent = "attachment-claimed"
	const named = "attachment-named"
	uploadID := ok(member, "attachment.put", put(partial, 2))["upload"].(string)
	finishedID := attachmentID(ok(member, "attachment.put", put(finished, 1)))
	folderID := attachmentID(ok(member, "attachment.folder", map[string]any{"name": "folder", "draft": folderDraft}))
	ok(member, "attachment.put", map[string]any{
		"name": "small.txt", "mime": "text/plain", "bytes": json.Number("1"), "data": "YQ==", "folder": folderID, "rel_path": "small.txt",
	})
	folderUpload := ok(member, "attachment.put", map[string]any{
		"name": "large.txt", "mime": "text/plain", "bytes": json.Number(strconv.Itoa(MaxUnsent - 5)), "data": "YQ==", "folder": folderID, "rel_path": "large.txt",
	})["upload"].(string)
	_, err = call(member, "attachment.put", put(sent, 1))
	wantErr(t, err, "refused", "", "limit")

	// The other person cannot delete a draft. Repeating a key does not inflate the count.
	discard(other, 0, 0, finished)
	if _, err := files.Lookup(finishedID); err != nil {
		t.Fatal(err)
	}
	discard(device, 3, 0, partial, finished, folderDraft, partial)
	const agentCaller = false
	for _, id := range []string{finishedID, folderID} {
		_, err := files.CheckMessage(database, "", "attachments", []string{id}, agentCaller)
		wantErr(t, err, "not_found", "", "")
		if files.Removed(id) {
			t.Fatalf("discard left a removal marker for %s", id)
		}
	}
	for _, id := range []string{uploadID, folderUpload} {
		for _, suffix := range []string{".json", ".part"} {
			if _, err := os.Stat(files.sub("uploads", id+suffix)); !os.IsNotExist(err) {
				t.Fatalf("upload %s still occupies storage: %v", id+suffix, err)
			}
		}
	}
	sentID := attachmentID(ok(member, "attachment.put", put(sent, 1)))
	namedID := attachmentID(ok(member, "attachment.put", put(named, 1)))
	tx, err := database.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := files.CheckMessage(tx, "", "attachments", []string{sentID}, agentCaller); err != nil {
		t.Fatal(err)
	}
	if err := Record(tx, 1, []Info{{ID: namedID}}); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	discard(member, 0, 2, sent, named)
	for _, id := range []string{sentID, namedID} {
		if _, err := files.Lookup(id); err != nil {
			t.Fatal(err)
		}
	}
	*now = now.Add(UploadTTL)
	ok(member, "attachment.put", put(early, 1))
	if _, found, err := db.Meta(database, (ownedDraft{Draft: early, Person: member.Key}).discardKey()); err != nil || found {
		t.Fatalf("expired draft marker remains: found=%v, err=%v", found, err)
	}
}

func TestDraftParameters(t *testing.T) {
	files, _, database := testStore(t)
	server := rpc.NewServer(founderAuth{}, "test", store.LatestVersion(), "local", func(string, ...any) {})
	server.DB = database
	Register(server, files, nil)
	member := rpc.Caller{Kind: "person", Role: "member", Key: "p1"}
	const draft = "validated-draft-key"
	for _, placement := range []map[string]any{
		{"draft": "short"}, {"draft": nil}, {"offset": json.Number("1")}, {"upload": "1111111111111111"},
		{"folder": "1111111111111111"}, {"destination": "drop"},
	} {
		params := map[string]any{"draft": draft, "request_id": "put", "name": "test.txt", "mime": "text/plain", "bytes": json.Number("1"), "data": "YQ=="}
		for field, value := range placement {
			params[field] = value
		}
		_, err := server.Dispatch(member, "test", "", "attachment.put", params)
		wantErr(t, err, "bad_request", "draft", "")
	}
	for _, keys := range []any{draft, []any{}, make([]any, 21), []any{draft, "short"}} {
		_, err := server.Dispatch(member, "test", "", "attachment.discard", map[string]any{"drafts": keys, "request_id": "discard"})
		wantErr(t, err, "bad_request", "drafts", "")
	}
}
