package db

import (
	"strings"
	"testing"
)

// A task number that names no task is refused with the newest one; code, T0 and a time are not task numbers.
func TestMissingTaskRefSkipsCodeAndNamesTheNewest(t *testing.T) {
	q := open(t)
	if _, err := q.Exec("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(5, 'x', 'bob', 'amy', 1)"); err != nil {
		t.Fatal(err)
	}
	for text, want := range map[string]string{
		"as T5 says":                "",
		"T5 then T6":                "there is no task T6 (the newest is T5)",
		"`func f[T7 any]()` and T0": "",
		"```\n[T8, T9]\n```\nat 2026-12-02T18:41": "",
		"T99999999999999999999":                   "there is no task T99999999999999999999",
	} {
		got, err := MissingTaskRef(q, text)
		if err != nil || (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("%q: %q %v", text, got, err)
		}
	}
}
