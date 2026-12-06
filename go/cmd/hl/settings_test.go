package main

import (
	"reflect"
	"testing"
)

func TestSettingArgReadsTheValueAsItsKind(t *testing.T) {
	cases := []struct {
		kind, text string
		want       any
		ok         bool
	}{
		{"bool", "on", true, true}, {"bool", "false", false, true}, {"bool", "yes", nil, false},
		{"int", "300", int64(300), true}, {"int", "3k", int64(0), false},
		{"list", "Read, WebFetch", []any{"Read", "WebFetch"}, true}, {"list", "", []any{}, true},
		{"choice", "high", "high", true}, {"number", "19.5", 19.5, true}, {"number", "lots", 0.0, false},
	}
	for _, c := range cases {
		got, ok := settingArg(c.kind, c.text)
		if ok != c.ok || ok && !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s %q: %v %v", c.kind, c.text, got, ok)
		}
	}
}
