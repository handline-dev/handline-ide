package compose

import (
	"os"
	"reflect"
	"testing"
)

func TestAHeldProcessTableIsReadOnceAndAgainForAProcessItDoesNotList(t *testing.T) {
	release := holdProcs()
	defer release()
	first := parents(os.Getpid())
	if first == nil {
		t.Fatal("no process table")
	}
	if again := parents(os.Getpid()); reflect.ValueOf(again).Pointer() != reflect.ValueOf(first).Pointer() {
		t.Fatal("a held table was read again")
	}
	if again := parents(1 << 30); reflect.ValueOf(again).Pointer() == reflect.ValueOf(first).Pointer() {
		t.Fatal("a process the table does not list did not read it again")
	}
	release()
	if procs.table != nil {
		t.Fatal("the table outlived its hold")
	}
}
