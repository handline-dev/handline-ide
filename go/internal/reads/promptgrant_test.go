package reads

import "testing"

// A capture prompt says what it asks for: control when its detail says so, capture otherwise; other sources carry no grant.
func TestPromptOfSaysTheCaptureGrant(t *testing.T) {
	for detail, want := range map[string]any{
		`{"source":"capture","kind":"control","app":{"bundle":"b","name":"n"}}`: "control",
		`{"source":"capture","kind":"capture","app":{"bundle":"b","name":"n"}}`: "capture",
		`{"source":"capture","app":{"bundle":"b","name":"n"}}`:                  "capture",
		`{"source":"hook","kind":"control"}`:                                    nil,
	} {
		p := promptOf("a1", row{"kind": "permission", "fingerprint": "f", "panel": "[]", "detail": detail, "first_seen": int64(1), "last_seen": int64(1), "answerable": int64(1)})
		if p["grant"] != want {
			t.Errorf("%s: grant %v, want %v", detail, p["grant"], want)
		}
	}
}
