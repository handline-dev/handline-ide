package nodes

import (
	"fmt"
	"testing"
)

// Each run names the call whose command it is, whatever order the calls were told in, and once: two calls of one command go in the
// order they were told; a command no call names as whole words, an ended call, and another agent's run get none; past UseCallsKept
// the oldest call is forgotten.
func TestARunNamesTheCallThatRanIt(t *testing.T) {
	r := &Registry{}
	r.tellCall("a1", "u0", "hl use heavy -- go test ./b/...")
	r.forgetCall("a1", "u0")
	r.tellCall("a1", "u1", "hl use heavy -- go test ./a/... 2>&1 | tail -5")
	r.tellCall("a1", "u2", "hl use heavy -- pnpm test")
	r.tellCall("a1", "u3", "hl use heavy -- pnpm test")
	for _, c := range []struct {
		agent string
		argv  []string
		want  string
	}{
		{"a1", []string{"go", "test", "./b/..."}, ""},
		{"a1", []string{"go", "test", "./a"}, ""},
		{"a1", []string{"go", "test", "./a/..."}, "u1"},
		{"a1", []string{"go", "test", "./a/..."}, ""},
		{"a2", []string{"pnpm", "test"}, ""},
		{"a1", []string{"test", "pnpm"}, ""},
		{"a1", []string{"pnpm", "test"}, "u2"},
		{"a1", []string{"pnpm", "test"}, "u3"},
		{"a1", []string{"pnpm", "test"}, ""},
	} {
		if got := r.callServed(c.agent, c.argv); got != c.want {
			t.Fatalf("%s %v: %q, want %q", c.agent, c.argv, got, c.want)
		}
	}
	for i := range UseCallsKept + 1 {
		r.tellCall("a1", fmt.Sprint("k", i), fmt.Sprint("hl use heavy -- make k", i))
	}
	if r.callServed("a1", []string{"make", "k0"}) != "" || r.callServed("a1", []string{"make", "k1"}) != "k1" {
		t.Fatal("the oldest call past the limit is kept, or the next one is not")
	}
}

// An argv word is found only whole: bounded by a space, quote, operator or an end.
func TestHoldsInOrderTakesWholeWords(t *testing.T) {
	for _, c := range []struct {
		command string
		words   []string
		want    bool
	}{
		{"hl use heavy -- go test -run 'TestA$'", []string{"go", "test", "-run", "TestA$"}, true},
		{`hl use heavy -- sh -c "make all"&&echo`, []string{"sh", "-c", "make all"}, true},
		{"hl use heavy -- go test ./ab/... ./a", []string{"go", "test", "./a"}, true},
		{"hl use heavy -- go test ./ab/...", []string{"go", "test", "./a"}, false},
		{"hl use heavy -- gotest", []string{"go"}, false},
	} {
		if got := holdsInOrder(c.command, c.words); got != c.want {
			t.Errorf("%q %q: %v", c.command, c.words, got)
		}
	}
}
