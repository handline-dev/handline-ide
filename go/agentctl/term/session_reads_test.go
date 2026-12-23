package term_test

import (
	"testing"
)

func TestAvailableIsTheHosts(t *testing.T) {
	if !newTerm(&fakeHost{}).Available() {
		t.Fatal("the fake host is available")
	}
}
