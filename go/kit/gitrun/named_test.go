package gitrun

import (
	"slices"
	"testing"
)

func TestNamedTasksReadsTheLastParenthesis(t *testing.T) {
	for subject, want := range map[string][]int64{
		"fix (T12)":                 {12},
		"a (b) fix (T12, T13)":      {12, 13},
		"fix (T12) and more":        {12},
		"fix (T+12, T, 12, Tx, T0)": nil,
		"no task":                   nil,
		"fix (T12":                  nil,
	} {
		if got := NamedTasks(subject); !slices.Equal(got, want) {
			t.Errorf("NamedTasks(%q) = %v, want %v", subject, got, want)
		}
	}
}
