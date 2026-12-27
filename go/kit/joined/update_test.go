package joined

import (
	"reflect"
	"testing"
)

func TestUpdateDoesNotOverwriteAReplacementJoin(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	old := Master{Addr: "old:1", Token: "old-test-token"}
	newer := Master{Addr: "new:2", Token: "new-test-token", Cluster: "New"}
	if err := Keep(home, old); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, newer); err != nil {
		t.Fatal(err)
	}
	updated, err := Update(home, old.Token, func(master *Master) { master.Addr = "stale:3" })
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
	if got, ok := Of(home); !ok || got.Number != 2 || got.Addr != newer.Addr || got.Cluster != newer.Cluster {
		t.Fatal("the current update did not preserve the other fields")
	}
}
