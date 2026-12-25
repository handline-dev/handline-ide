package phone

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAFileLargerThanOneChunkIsPutInPartsAndGivesItsAttachment(t *testing.T) {
	path := filepath.Join(t.TempDir(), "big.bin")
	data := []byte(strings.Repeat("x", shareChunk+10))
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	var offsets []any
	call := func(method string, params map[string]any, out any) error {
		offsets = append(offsets, params["offset"])
		r := out.(*struct {
			Upload     string `json:"upload"`
			Received   int64  `json:"received"`
			Attachment *struct {
				ID string `json:"id"`
			} `json:"attachment"`
		})
		if len(offsets) == 1 {
			r.Upload, r.Received = "u1", shareChunk
			return nil
		}
		if params["upload"] != "u1" {
			t.Fatalf("second part names upload %v", params["upload"])
		}
		r.Attachment = &struct {
			ID string `json:"id"`
		}{ID: "att1"}
		return nil
	}
	id, err := putFile(call, sharedFile{Path: path, Name: "big.bin"})
	if err != nil || id != "att1" {
		t.Fatalf("id %q err %v", id, err)
	}
	if len(offsets) != 2 || offsets[0] != nil || offsets[1] != int64(shareChunk) {
		t.Fatalf("offsets %v", offsets)
	}
}

func TestAnEmptyFileIsRefusedBeforeAnythingIsSent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "empty")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	call := func(string, map[string]any, any) error { t.Fatal("called"); return nil }
	if _, err := putFile(call, sharedFile{Path: path, Name: "empty"}); err == nil {
		t.Fatal("empty file accepted")
	}
}
