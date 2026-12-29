package main

import (
	"testing"
	"time"
)

func TestSimSpanReadsASpanAndRefusesABadOne(t *testing.T) {
	p, _ := parse([]string{"--for", "1.5s", "--hold=0", "up"}, []string{"--for", "--hold"}, nil, nil)
	if d, ok := simSpan(p, "--for"); !ok || d != 1500*time.Millisecond {
		t.Errorf("--for = %v %v", d, ok)
	}
	if d, ok := simSpan(p, "--hold"); !ok || d != 0 {
		t.Errorf("--hold = %v %v", d, ok)
	}
	for _, bad := range []string{"-1s", "31s", "fast", "5"} {
		p, _ := parse([]string{"--for=" + bad}, []string{"--for"}, nil, nil)
		if _, ok := simSpan(p, "--for"); ok {
			t.Errorf("%s was accepted", bad)
		}
	}
}
