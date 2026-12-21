package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnOfficeChangeIsReadAsTheOfficeShowsIt(t *testing.T) {
	dir := t.TempDir()
	picture, notes := filepath.Join(dir, "shot.png"), filepath.Join(dir, "notes.txt")
	for file, text := range map[string]string{picture: "\x89PNG\r\n\x1a\n", notes: "hello"} {
		if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		args []string
		want string
	}{
		{[]string{"place", "board", "3,1"}, "place board [2 0]"},
		{[]string{"move", "p3", "left", "2", "front"}, "move p3 [-2 1]"},
		{[]string{"move", "p3", "right", "back", "3"}, "move p3 [1 -3]"},
		{[]string{"hang", "p7", "page", "/tasks", "--title", "Our board", "--say", "why"}, "hang p7 page /tasks Our board"},
		{[]string{"hang", "https://example.com", "--at", "3,2", "--title", "Site"}, "hang at [2 1] link https://example.com Site"},
		{[]string{"hang", os.TempDir() + "/no-such.png"}, "refused"},
		{[]string{"hang", "/no-such-folder/12"}, "hang page /no-such-folder/12 "},
		{[]string{"hang", picture}, "hang picture " + picture + " "},
		{[]string{"hang", notes}, "hang file " + notes + " "},
		{[]string{"hang", "example.com"}, "refused"},
		{[]string{"hang", dir}, "refused"},
		{[]string{"hang", "https://example.com", "--at", "0,2"}, "refused"},
		{[]string{"hang", "p7", "page", "/tasks", "--at", "1,2"}, "refused"},
		{[]string{"unhang", "p7", "h2"}, "unhang p7 h2"},
		{[]string{"remove", "p2", "--dry-run"}, "remove p2 dry"},
		{[]string{"turn", "p4"}, "turn p4"},
		{[]string{"turn", "p4", "right"}, "refused"},
		{[]string{"place", "board", "0,1"}, "refused"},
		{[]string{"place", "board", "-1,1"}, "refused"},
		{[]string{"move", "p3"}, "refused"},
		{[]string{"move", "p3", "up", "2"}, "refused"},
		{[]string{"move", "p3", "left", "0"}, "refused"},
		{[]string{"remove", "p2", "--title", "x"}, "refused"},
		{[]string{"lock", "p2"}, "refused"},
	} {
		a, ok := officeOp(c.args[0], c.args[1:])
		got := "refused"
		if ok {
			op := a.op
			switch op.Op {
			case "place":
				got = fmt.Sprintf("place %s %v", op.Kind, *op.At)
			case "move":
				got = fmt.Sprintf("move %s %v", op.Piece, *op.By)
			case "hang":
				where := op.Piece
				if op.At != nil {
					where = fmt.Sprintf("at %v", *op.At)
				}
				got = strings.TrimPrefix(fmt.Sprintf("%s %s %s %s", where, op.Pin.Kind, op.Pin.Ref, op.Pin.Title), " ")
				got = "hang " + got
			case "unhang":
				got = fmt.Sprintf("unhang %s %s", op.Piece, op.PinID)
			case "turn":
				got = "turn " + op.Piece
			case "remove":
				got = "remove " + op.Piece
				if a.p.flags["--dry-run"] {
					got += " dry"
				}
			}
		}
		if got != c.want {
			t.Errorf("%v: got %q, want %q", c.args, got, c.want)
		}
	}
}
