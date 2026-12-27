package protected

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"sync"
	"testing"
)

func newStore(t *testing.T) *Store {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	t.Setenv("HANDLINE_AGENT", "")
	return New(filepath.Join(t.TempDir(), "home"))
}

func TestPutGetDeleteAndPrivateFolders(t *testing.T) {
	s := newStore(t)
	if _, ok := s.Get("trust", "roots.json"); ok {
		t.Fatal("an entry from nowhere")
	}
	if err := s.Put("trust", "roots.json", "[]"); err != nil {
		t.Fatal(err)
	}
	if v, ok := s.Get("trust", "roots.json"); !ok || v != "[]" {
		t.Fatalf("%q %v", v, ok)
	}
	for _, d := range []string{s.Root, filepath.Join(s.Root, "trust")} {
		if st, err := os.Stat(d); err != nil || st.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v %v", d, st, err)
		}
	}
	if err := s.Delete("trust", "roots.json"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete("trust", "roots.json"); err != nil {
		t.Fatalf("deleting nothing: %v", err)
	}
	if _, ok := s.Get("trust", "roots.json"); ok {
		t.Fatal("still there")
	}
}

func TestOnlyPlainNamesAreEntries(t *testing.T) {
	s := newStore(t)
	for _, bad := range [][2]string{{"..", "x"}, {"a", "../x"}, {"a/b", "x"}, {"a", ".hidden"}, {"", "x"}} {
		if err := s.Put(bad[0], bad[1], "v"); err == nil {
			t.Errorf("wrote %v", bad)
		}
		if _, ok := s.Get(bad[0], bad[1]); ok {
			t.Errorf("read %v", bad)
		}
	}
}

func TestAnAgentSessionCannotWrite(t *testing.T) {
	s := newStore(t)
	t.Setenv("HANDLINE_AGENT", "worker")
	for _, err := range []error{s.Put("n", "x", "v"), s.Delete("n", "x"), s.Ensure("n"), s.Update("n", "x", func(string, bool) (string, bool, error) { return "v", true, nil })} {
		if !errors.Is(err, ErrNotTheFounder) {
			t.Errorf("%v", err)
		}
	}
	t.Setenv("HANDLINE_AGENT", "human")
	if err := s.Put("n", "x", "v"); err != nil {
		t.Fatalf("the founder's own name writes: %v", err)
	}
}

func TestConcurrentUpdatesKeepEveryIncrement(t *testing.T) {
	for _, useKeeper := range []bool{false, true} {
		t.Run(strconv.FormatBool(useKeeper), func(t *testing.T) {
			store := newStore(t)
			if useKeeper {
				Keep(memory{})
				t.Cleanup(func() { Keep(nil) })
				store = New("test-home")
			}
			var workers sync.WaitGroup
			errors := make(chan error, 2)
			for range 2 {
				workers.Add(1)
				go func() {
					defer workers.Done()
					for range 50 {
						if err := store.Update("counter", "value", func(old string, ok bool) (string, bool, error) {
							value := 0
							if ok {
								var err error
								value, err = strconv.Atoi(old)
								if err != nil {
									return "", false, err
								}
							}
							return strconv.Itoa(value + 1), true, nil
						}); err != nil {
							errors <- err
							return
						}
					}
				}()
			}
			workers.Wait()
			close(errors)
			for err := range errors {
				t.Fatal(err)
			}
			if got, ok := store.Get("counter", "value"); !ok || got != "100" {
				t.Fatalf("counter: %q %v", got, ok)
			}
		})
	}
}

type memory map[[3]string]string

func (m memory) Get(root, ns, name string) (string, error) { return m[[3]string{root, ns, name}], nil }

func (m memory) Put(root, ns, name, value string) error {
	m[[3]string{root, ns, name}] = value
	return nil
}

func (m memory) Delete(root, ns, name string) error {
	delete(m, [3]string{root, ns, name})
	return nil
}

func TestAKeeperKeepsEachHomesEntriesByItsNameAndNoFile(t *testing.T) {
	files := newStore(t) // made before: it keeps to its files
	root := os.Getenv("HANDLINE_TEST_ROOT")
	m := memory{}
	Keep(m)
	t.Cleanup(func() { Keep(nil) })
	a, b := New("aaaa"), New("bbbb")
	for s, v := range map[*Store]string{a: "one", b: "two"} {
		if err := errors.Join(s.Ensure("master"), s.Put("master", "credential", v)); err != nil {
			t.Fatal(err)
		}
	}
	if v, ok := a.Get("master", "credential"); !ok || v != "one" || m[[3]string{"aaaa", "master", "credential"}] != "one" {
		t.Fatalf("%q %v %v", v, ok, m)
	}
	if err := a.Delete("master", "credential"); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Get("master", "credential"); ok {
		t.Fatal("still there")
	}
	if v, ok := b.Get("master", "credential"); !ok || v != "two" {
		t.Fatalf("the other home's entry: %q %v", v, ok)
	}
	if err := a.Put("..", "x", "v"); err == nil {
		t.Fatal("a name that is not plain")
	}
	t.Setenv("HANDLINE_AGENT", "worker")
	if err := a.Put("n", "x", "v"); !errors.Is(err, ErrNotTheFounder) {
		t.Fatalf("an agent's write: %v", err)
	}
	if left, _ := os.ReadDir(root); len(left) != 0 {
		t.Fatalf("files were written: %v", left)
	}
	if _, ok := files.Get("master", "credential"); ok {
		t.Fatal("a store of files reads the keeper")
	}
}
