package joined

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/protected"
)

func TestUpdateDoesNotOverwriteAReplacementJoin(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	old := Master{Addrs: []string{"old:1"}, Token: "old-test-token"}
	newer := Master{Addrs: []string{"new:2"}, Token: "new-test-token", Cluster: "New"}
	if err := Keep(home, old); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, newer); err != nil {
		t.Fatal(err)
	}
	updated, err := Update(home, old.Token, func(master *Master) { master.Addrs = []string{"stale:3"} })
	if err != nil || updated {
		t.Fatalf("stale update: %v %v", updated, err)
	}
	if got, ok := Of(home); !ok || !reflect.DeepEqual(got, newer) {
		t.Fatal("the replacement join was changed")
	}
	updated, err = Update(home, newer.Token, func(master *Master) { master.Number = 2 })
	if err != nil || !updated {
		t.Fatalf("current update: %v %v", updated, err)
	}
	if got, ok := Of(home); !ok || got.Number != 2 || !slices.Equal(got.Addrs, newer.Addrs) || got.Cluster != newer.Cluster {
		t.Fatal("the current update did not preserve the other fields")
	}
}

// A master kept before it had a list of doors holds its one address as "master": it reads as a list of that one, and keeping it
// again writes the list.
func TestAMasterKeptWithOneAddressReadsAsAList(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	t.Cleanup(func() { _ = Forget(home) })
	if err := protected.New(home).Put(ns, name, `{"master":"studio.local:7443","fp":"ab","token":"hld_x","device":"dev_1"}`); err != nil {
		t.Fatal(err)
	}
	got, ok := Of(home)
	if !ok || !slices.Equal(got.Addrs, []string{"studio.local:7443"}) || got.Fingerprint != "ab" {
		t.Fatalf("read %+v", got)
	}
	got.Addrs = append(got.Addrs, "192.168.0.5:7443")
	if err := Keep(home, got); err != nil {
		t.Fatal(err)
	}
	raw, _ := protected.New(home).Get(ns, name)
	if strings.Contains(raw, `"master"`) {
		t.Fatalf("the old key was written again: %s", raw)
	}
	if again, _ := Of(home); !slices.Equal(again.Addrs, got.Addrs) {
		t.Fatalf("kept %+v", again)
	}
}
