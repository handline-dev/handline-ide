package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestChatsReadTextNamesThePageAndTheNext(t *testing.T) {
	got := chatsReadText(obj{"id": "abc12345", "tool": "claude", "folder": "/repo", "page": 1.0, "pages": 3.0, "text": "you: hi\n"})
	for _, want := range []string{"page 1 of 3", "you: hi", "next: hl chats read abc12345 --page 2"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q is missing from %q", want, got)
		}
	}
	if last := chatsReadText(obj{"id": "abc12345", "page": 3.0, "pages": 3.0}); strings.Contains(last, "next:") {
		t.Errorf("the last page points on: %q", last)
	}
}

func TestChatsSearchTextAndEmpty(t *testing.T) {
	got := chatsSearchText(obj{"hits": []any{obj{"id": "abc12345", "page": 2.0, "line": "you: login"}}})
	if got != "abc12345 page 2: you: login\n" {
		t.Errorf("search = %q", got)
	}
	if chatsSearchText(obj{}) != "no chat says that\n" {
		t.Error("an empty search says nothing found")
	}
}

func TestChatsRefusesFormsItDoesNotTake(t *testing.T) {
	for _, args := range [][]string{nil, {"read"}, {"list", "x"}, {"search"}, {"list", "--since", "soon"}, {"read", "abc12345", "--page", "x"}, {"watch"}} {
		if _, ok := chatsCmd(nil, args); ok {
			t.Errorf("%v is taken", args)
		}
	}
}

func TestChatsListAllPagesBack(t *testing.T) {
	full := func(prefix string) []any {
		var out []any
		for i := 0; i < chatsListPage; i++ {
			out = append(out, map[string]any{"id": fmt.Sprintf("%s%d", prefix, i), "last": fmt.Sprintf("2026-12-%02dT10:00:00Z", 30-i%28)})
		}
		return out
	}
	first := full("a")
	var befores []any
	call := func(_ string, params map[string]any) (obj, error) {
		befores = append(befores, params["before"])
		if params["before"] == nil {
			return obj{"chats": first}, nil
		}
		// the second page repeats one chat of the first and ends short
		return obj{"chats": []any{first[0], map[string]any{"id": "old", "last": "2026-11-01T10:00:00Z"}}}, nil
	}
	got, err := chatsListAll(call, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(list(got, "chats")); n != chatsListPage+1 {
		t.Fatalf("got %d chats, want %d", n, chatsListPage+1)
	}
	if len(befores) != 2 || befores[1] != str(first[chatsListPage-1].(map[string]any), "last") {
		t.Fatalf("before values %v", befores)
	}
}

func TestChatsListAllKeepsEqualTimePages(t *testing.T) {
	same := "2026-12-20T10:00:00.5Z"
	page := func(from, n int) []any {
		var out []any
		for i := from; i < from+n; i++ {
			out = append(out, map[string]any{"id": fmt.Sprintf("c%03d", i), "last": same})
		}
		return out
	}
	call := func(_ string, params map[string]any) (obj, error) {
		switch params["before_id"] {
		case nil:
			return obj{"chats": page(0, chatsListPage)}, nil
		case fmt.Sprintf("c%03d", chatsListPage-1):
			return obj{"chats": page(chatsListPage, 10)}, nil
		}
		t.Fatalf("unexpected cursor %v %v", params["before"], params["before_id"])
		return nil, nil
	}
	got, err := chatsListAll(call, map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(list(got, "chats")); n != chatsListPage+10 {
		t.Fatalf("got %d chats, want %d", n, chatsListPage+10)
	}
}
