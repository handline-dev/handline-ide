package main

import (
	"reflect"
	"testing"
)

// Text that is no value of its kind goes as text, for setting.set to refuse with why.
func TestSettingArgReadsTheValueAsItsKind(t *testing.T) {
	cases := []struct {
		kind, text string
		want       any
	}{
		{"bool", "on", true}, {"bool", "false", false}, {"bool", "yes", "yes"},
		{"int", "300", int64(300)}, {"int", "3k", "3k"},
		{"list", "Read, WebFetch", []any{"Read", "WebFetch"}}, {"list", "", []any{}},
		{"choice", "high", "high"}, {"number", "19.5", 19.5}, {"number", "lots", "lots"}, {"", "x", "x"},
	}
	for _, c := range cases {
		if got := settingArg(c.kind, c.text); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %#v", c.kind, c.text, got)
		}
	}
}
