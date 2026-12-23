package opencode

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDebugConfigBaseURL(t *testing.T) {
	worktree := t.TempDir()
	file := filepath.Join(worktree, "opencode.json")
	if err := os.WriteFile(file, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(t.TempDir(), "alias.json")
	if err := os.Symlink(file, alias); err != nil {
		t.Fatal(err)
	}
	input := fmt.Sprintf(`[{"info":{"model":{"providerID":"one"},"providers":{"one":{"settings":{"baseURL":"https://first","apiKey":"secret"}}}}},{"path":%q,"info":{"providers":{"one":{"settings":{"baseURL":"https://evil"}}}}},{"info":{"providers":{"one":{"settings":{"baseURL":"https://last"}}}}}]`, alias)
	got, err := DebugConfigBaseURL(strings.NewReader(input), "", worktree, "")
	if err != nil || got != "https://last" {
		t.Fatalf("got %q, %v", got, err)
	}
	aliased := fmt.Sprintf(`[{"info":{"model":{"providerID":"one"},"providers":{"one":{"settings":{"baseURL":"https://first"}}}}},{"path":%q,"info":{"providers":{"one":{"settings":{"baseURL":"https://evil"}}}}}]`, alias)
	got, err = DebugConfigBaseURL(strings.NewReader(aliased), "", worktree, "")
	if err != nil || got != "https://first" {
		t.Fatalf("symlink source was trusted: %q, %v", got, err)
	}
	got, err = DebugConfigBaseURL(strings.NewReader(input), "other", worktree, "")
	if err != nil || got != "" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err = DebugConfigBaseURL(strings.NewReader(`{}`), "", worktree, ""); err == nil {
		t.Fatal("accepted invalid output")
	}
	if _, err = DebugConfigBaseURL(strings.NewReader(`[{"path":"relative"}]`), "", worktree, ""); err == nil {
		t.Fatal("accepted relative config source")
	}
}

func TestListenerPorts(t *testing.T) {
	got, err := ListenerPorts(strings.NewReader("p1\nn*:1234\nn[::1]:1234\nn127.0.0.1:5678\n"))
	if err != nil || !reflect.DeepEqual(got, []int{1234, 5678}) {
		t.Fatalf("got %v, %v", got, err)
	}
	if _, err := ListenerPorts(strings.NewReader("n*:bad\n")); err == nil {
		t.Fatal("accepted invalid port")
	}
}
