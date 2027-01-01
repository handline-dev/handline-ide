package github

import "testing"

func TestConnNumber(t *testing.T) {
	for _, test := range []struct {
		id     string
		number int64
		ok     bool
	}{
		{"", 0, true}, {"1-ab", 1, true}, {"42-0123", 42, true}, {"0-ab", 0, false},
		{"01-ab", 0, false}, {"1-xyz", 0, false}, {"1-a", 0, false}, {"old-id", 0, false},
	} {
		got, ok := ConnNumber(test.id)
		if got != test.number || ok != test.ok {
			t.Errorf("%q: %d %v", test.id, got, ok)
		}
	}
}
