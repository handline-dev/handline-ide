package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestLineAndCoversArgs(t *testing.T) {
	p, _ := parse([]string{"--line", "shows A", "--line", "3=shows C", "--line=2=", "--covers", "1, 3"}, []string{"--line", "--covers"}, nil, nil)
	lines, ok := lineArgs(p)
	if !ok || fmt.Sprint(lines) != "[map[text:shows A] map[n:3 text:shows C] map[n:2 text:]]" {
		t.Fatalf("%v %v", lines, ok)
	}
	if _, ok := newLineArgs(p); ok {
		t.Fatal("a new task takes no numbered line")
	}
	if covers, given, ok := coversArg(p); !ok || !given || fmt.Sprint(covers) != "[1 3]" {
		t.Fatalf("%v", covers)
	}
	for _, v := range []string{"none", "x", "0"} {
		p, _ := parse([]string{"--covers", v}, []string{"--covers"}, nil, nil)
		covers, given, ok := coversArg(p)
		if ok != (v == "none") || (v == "none" && (!given || len(covers) != 0)) {
			t.Errorf("--covers %s: %v %v %v", v, covers, given, ok)
		}
	}
}

func TestTaskShowPrintsTheDoneLinesAndWhoCoversThem(t *testing.T) {
	task := obj{"id": float64(7), "title": "t", "to": "w", "state": "draft",
		"lines": []any{obj{"n": float64(1), "text": "shows A", "covered_by": []any{float64(8)}}, obj{"n": float64(3), "text": "shows C", "covered_by": []any{}}},
		"subtasks": []any{obj{"id": float64(8), "owner": "x", "state": "draft", "title": "a", "covers": []any{float64(1)}, "covers_none": false},
			obj{"id": float64(9), "owner": "y", "state": "draft", "title": "b", "covers": []any{}, "covers_none": true}},
	}
	got := strings.Join(detailLines(task, 0, ""), "\n")
	for _, want := range []string{"\ndone lines\n  1. shows A   covered by T8\n  3. shows C   [no sub-task covers it]\n",
		"  T8 (x, draft)  a   covers 1\n", "  T9 (y, draft)  b   [covers no line]"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in\n%s", want, got)
		}
	}
	plain := strings.Join(detailLines(obj{"id": float64(7), "title": "t", "subtasks": []any{obj{"id": float64(8), "title": "a"}}}, 0, ""), "\n")
	if strings.Contains(plain, "done lines") || strings.Contains(plain, "covers") {
		t.Fatalf("a task without lines prints as before:\n%s", plain)
	}
}

func TestAnswerArgs(t *testing.T) {
	p, _ := parse([]string{"--answer", "1=test:TestX", "--answer", "2=picture:/tmp/a.png"}, []string{"--answer"}, nil, nil)
	got, ok := answerArgs(p)
	if !ok || fmt.Sprint(got) != "[map[n:1 test:TestX] map[n:2 picture:/tmp/a.png]]" {
		t.Fatalf("%v %v", got, ok)
	}
	for _, v := range []string{"x=test:A", "1=file:a", "1=test:", "0=test:A"} {
		p, _ := parse([]string{"--answer", v}, []string{"--answer"}, nil, nil)
		if _, ok := answerArgs(p); ok {
			t.Errorf("--answer %s taken", v)
		}
	}
}
