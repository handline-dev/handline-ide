package clustertest

import (
	"fmt"
	"reflect"
	"testing"
)

func TestRigDuplicateDeliveries(t *testing.T) {
	launch := fmt.Sprintf("This is a fresh session and your context is empty. You hold T%d: read it with `hl task show T%d` and carry on with it.", 1, 1)
	got := launch + "\n" + launch + "\nhello\nhello\n"
	if want, got := []string{"hello"}, duplicateDeliveries(got, launch+"\n"+launch); !reflect.DeepEqual(got, want) {
		t.Fatalf("duplicates %q, want %q", got, want)
	}
	actual := "a launch containing a person's message"
	if want, got := []string{actual}, duplicateDeliveries(actual+"\n"+actual, actual+"\n"+actual); !reflect.DeepEqual(got, want) {
		t.Fatalf("message in launches: duplicates %q, want %q", got, want)
	}
}
