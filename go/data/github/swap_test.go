package github

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
)

func TestConnectionFolderReplacesThePairWithoutAPathGap(t *testing.T) {
	home := t.TempDir()
	put := func(login string, id int64) {
		t.Helper()
		dir, err := Pending(home, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Keep(home, "p1", dir, Who{ID: id, Login: login, Conn: fmt.Sprintf("%d-ab", id)}); err != nil {
			t.Fatal(err)
		}
	}
	put("old", 1)
	var wg sync.WaitGroup
	done := make(chan struct{})
	missing := make(chan error, 1)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			select {
			case <-done:
				return
			default:
			}
			if _, err := os.Stat(filepath.Join(Dir(home, "p1"), hostsFile)); err != nil {
				select {
				case missing <- err:
				default:
				}
				return
			}
		}
	}()
	for i := 0; i < 50; i++ {
		put("new", 2)
		put("old", 1)
	}
	close(done)
	wg.Wait()
	select {
	case err := <-missing:
		t.Fatalf("hosts path disappeared: %v", err)
	default:
	}
	who, ok := Connected(home, "p1")
	if !ok || who.Login != "old" || who.Conn != "1-ab" {
		t.Fatalf("account: %+v %v", who, ok)
	}
	if dropped, err := DropThrough(home, "p1", 0); err != nil || dropped {
		t.Fatalf("a different connection was dropped: %v %v", dropped, err)
	}
	if current, ok := Connected(home, "p1"); !ok || current.Conn != "1-ab" {
		t.Fatalf("connection changed: %+v %v", current, ok)
	}
	if err := Drop(home, "p1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := Connected(home, "p1"); ok {
		t.Fatal("dropped connection is still present")
	}
	if _, err := os.Stat(filepath.Join(Dir(home, "p1"), hostsFile)); err != nil {
		t.Fatal(err)
	}
}

func TestInventoryDistinguishesAbsentFromUnreadable(t *testing.T) {
	home := t.TempDir()
	for _, person := range []string{"p1", "p2", "p3"} {
		if err := os.MkdirAll(Dir(home, person), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(Dir(home, "p2"), whoFile), []byte("bad"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(Dir(home, "p3"), whoFile), []byte(`{"id":3,"login":"sample","conn":"3-ab"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	connections, unread := Inventory(home)
	if len(connections) != 0 || !slices.Equal(unread, []string{"p2", "p3"}) {
		t.Fatalf("inventory %v %v", connections, unread)
	}
	if err := os.WriteFile(filepath.Join(Dir(home, "p3"), hostsFile), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	connections, unread = Inventory(home)
	if connections["p3"].Conn != "3-ab" || !slices.Equal(unread, []string{"p2"}) {
		t.Fatalf("inventory %v %v", connections, unread)
	}
	if dropped, err := DropThrough(home, "p2", 1); err != nil || !dropped {
		t.Fatalf("unreadable drop %v %v", dropped, err)
	}
	if _, unread = Inventory(home); len(unread) != 0 {
		t.Fatalf("after drop: %v", unread)
	}
	broken := t.TempDir()
	if err := os.WriteFile(Root(broken), []byte("not a folder"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, unread = Inventory(broken); !slices.Equal(unread, []string{"*"}) {
		t.Fatalf("unlistable root: %v", unread)
	}
}

func TestInventoryRejectsMalformedConnectionIdentity(t *testing.T) {
	home := t.TempDir()
	for _, test := range []struct{ person, id string }{{"p1", ""}, {"p2", "2-ab"}, {"p3", "invalid"}} {
		dir := Dir(home, test.person)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, whoFile), []byte(fmt.Sprintf(`{"id":1,"login":"sample","conn":%q}`, test.id)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	connections, unread := Inventory(home)
	if len(connections) != 2 || connections["p2"].Conn != "2-ab" || !slices.Equal(unread, []string{"p3"}) {
		t.Fatalf("inventory: %+v, unread %v", connections, unread)
	}
}

func TestUnreadableFolderUsesLastSwappedIdentityForDrop(t *testing.T) {
	for _, test := range []struct {
		kept     string
		through  int64
		wantDrop bool
	}{
		{"2-aa", 1, false}, {"2-aa", 2, true}, {"1-aa", 1, true},
	} {
		home := t.TempDir()
		dir, err := Pending(home, "p1")
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := Keep(home, "p1", dir, Who{ID: 1, Login: "sample", Conn: test.kept}); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(Dir(home, "p1"), whoFile), []byte("invalid"), 0o600); err != nil {
			t.Fatal(err)
		}
		dropped, err := DropThrough(home, "p1", test.through)
		if err != nil || dropped != test.wantDrop {
			t.Fatalf("%+v: dropped %v, %v", test, dropped, err)
		}
	}
}

func TestFailedNewLoginDoesNotAdvanceDropFence(t *testing.T) {
	home := t.TempDir()
	dir, err := Pending(home, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, "p1", dir, Who{ID: 1, Login: "sample", Conn: "1-aa"}); err != nil {
		t.Fatal(err)
	}
	if _, err := Pending(home, "p1"); err != nil {
		t.Fatal(err)
	} // the next login did not finish
	if err := os.WriteFile(filepath.Join(Dir(home, "p1"), whoFile), []byte("invalid"), 0o600); err != nil {
		t.Fatal(err)
	}
	if dropped, err := DropThrough(home, "p1", 1); err != nil || !dropped {
		t.Fatalf("the old unreadable connection was not dropped: %v, %v", dropped, err)
	}
}

func TestMissingIdentityIsUnreadableUntilMarkedDrop(t *testing.T) {
	home := t.TempDir()
	dir, err := Pending(home, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, "p1", dir, Who{ID: 2, Login: "sample", Conn: "2-aa"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(Dir(home, "p1"), whoFile)); err != nil {
		t.Fatal(err)
	}
	if _, unread := Inventory(home); !slices.Equal(unread, []string{"p1"}) {
		t.Fatalf("missing identity: %v", unread)
	}
	if dropped, err := DropThrough(home, "pp1", 1); err != nil || dropped {
		t.Fatalf("invalid person: %v, %v", dropped, err)
	}
	if dropped, err := DropThrough(home, "p1", 1); err != nil || dropped {
		t.Fatalf("lower fence: %v, %v", dropped, err)
	}
	if dropped, err := DropThrough(home, "p1", 2); err != nil || !dropped {
		t.Fatalf("current fence: %v, %v", dropped, err)
	}
	if connections, unread := Inventory(home); len(connections) != 0 || len(unread) != 0 {
		t.Fatalf("marked drop: %v, %v", connections, unread)
	}
	mark, err := os.ReadFile(filepath.Join(Dir(home, "p1"), whoFile))
	if err != nil || string(mark) != `{"not_connected":true}` {
		t.Fatalf("mark %q: %v", mark, err)
	}
	dir, err = Pending(home, "p1")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, hostsFile), []byte("fixture"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Keep(home, "p1", dir, Who{ID: 3, Login: "new", Conn: "3-aa"}); err != nil {
		t.Fatal(err)
	}
	if who, ok := Connected(home, "p1"); !ok || who.Conn != "3-aa" {
		t.Fatalf("replacement: %+v, %v", who, ok)
	}
}
