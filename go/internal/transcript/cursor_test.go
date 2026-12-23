package transcript

import "testing"

func TestWriteFromDeduplicatesHolderRecords(t *testing.T) {
	database := newRows(t).DB
	row := []Row{{Kind: "text", Body: map[string]any{"text": "hello"}}}
	for _, test := range []struct {
		holder string
		seq    int64
		rows   []Row
		want   bool
	}{
		{"first", 1, row, true},
		{"first", 1, row, false},
		{"first", 3, nil, false},
		{"first", 2, row, true},
		{"first", 1, row, false},
		{"second", 1, row, true},
	} {
		written, err := WriteFrom(database, "agent", test.holder, test.seq, 1, test.rows)
		if err != nil || written != test.want {
			t.Fatalf("holder %s seq %d: written %v, error %v", test.holder, test.seq, written, err)
		}
	}
	var count int
	if err := database.QueryRow("SELECT COUNT(*) FROM transcript_events WHERE agent = ?", "agent").Scan(&count); err != nil || count != 3 {
		t.Fatalf("count %d, error %v", count, err)
	}
	bad := []Row{{Kind: "text", Body: map[string]any{"text": func() {}}}}
	if _, err := WriteFrom(database, "agent", "second", 2, 1, bad); err == nil {
		t.Fatal("invalid row was accepted")
	}
	if written, err := WriteFrom(database, "agent", "second", 2, 1, row); err != nil || !written {
		t.Fatalf("cursor moved on failed write: written %v, error %v", written, err)
	}
}
