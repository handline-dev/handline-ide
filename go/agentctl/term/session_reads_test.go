package term_test

import (
	"strings"
	"testing"
)

var exitOverWork = []string{"earlier output", strings.Repeat("▔", 20), " Background work is running", "",
	" ❯ 1. Exit and stop tasks", "   2. Stay", "", " Enter to confirm · Esc to cancel"}

func TestAvailableIsTheHosts(t *testing.T) {
	if !newTerm(&fakeHost{}).Available() {
		t.Fatal("the fake host is available")
	}
}
