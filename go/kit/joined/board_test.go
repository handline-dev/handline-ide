package joined

import (
	"testing"

	"github.com/handline/handline/go/kit/protected"
)

// A promotion drops the record of the home's own board: it runs the cluster's board now, and its own stays aside.
func TestLeadDropsTheRecordOfTheOwnBoard(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	home := t.TempDir()
	t.Cleanup(func() {
		_ = ForgetBoard(home)
		_ = Forget(home)
		_ = protected.New(home).Delete(ns, ownName)
	})
	m := Master{Addrs: []string{"master:1"}, Token: "hld_x", Device: "dev_1"}
	if err := KeepBoard(home, "db.set-aside-100.sqlite"); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, m); err != nil {
		t.Fatal(err)
	}
	if err := Lead(home, m); err != nil {
		t.Fatal(err)
	}
	if _, ok := BoardOf(home); ok || Holds(home) {
		t.Fatal("the record or the credential stayed")
	}
}
