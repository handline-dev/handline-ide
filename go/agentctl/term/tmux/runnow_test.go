package tmux_test

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// screenTmux is a tmux whose pane, 4 rows high, says the given cursor, last output time and deadness, and shows screen (a printf
// format: one history row, then the 4 screen rows).
func screenTmux(t *testing.T, cursorX, cursorY int, activity int64, dead bool, screen string) (log string) {
	t.Helper()
	log = fakeTmux(t)
	d := "0"
	if dead {
		d = "1"
	}
	head := strconv.Itoa(cursorX) + " " + strconv.Itoa(cursorY) + " 4 " + strconv.FormatInt(activity, 10) + " " + d
	script := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> " + log + "\ncase \"$4\" in display-message) echo '" + head + "'; printf '" + screen + "';; esac\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(log), "tmux"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return log
}

func TestARunAtAQuietPromptWaitsForTypingAndItsTailStopsAtThePromptRow(t *testing.T) {
	long, now := time.Now().Add(-time.Minute).Unix(), time.Now().Unix()
	for _, c := range []struct {
		name             string
		cursorX, cursorY int
		activity         int64
		dead             bool
		screen           string
		tail             []string
		input            bool
	}{
		{"quiet prompt", 10, 2, long, false, `one\n\ntwo\nPassword: \nbelow\n`, []string{"one", "two", "Password:"}, true},
		// echoed typing at the cursor's row is not read while it is typed, nor anything below the cursor
		{"typing", 13, 2, now, false, `one\ntwo\nthree\nToken: abc\nbelow\n`, []string{"one", "two", "three"}, false},
		{"cursor on a fresh row", 0, 1, long, false, `one\ntwo\n\n\n\n`, []string{"one", "two"}, false},
		{"cursor inside its row", 3, 0, long, false, `one\nPassword:\n\n\n\n`, []string{"one"}, false},
		{"wide text", 4, 0, long, false, `\n한글한글\n\n\n\n`, []string{}, false},
		{"wide prompt", 8, 0, long, false, `\n한글한글\n\n\n\n`, []string{"한글한글"}, true},
		{"ended", 10, 3, long, true, `one\n\nDone.\n\n\n`, []string{"one"}, false},
	} {
		log := screenTmux(t, c.cursorX, c.cursorY, c.activity, c.dead, c.screen)
		got, ok := atH.RunNow("%7", 3)
		if !ok || !slices.Equal(got.Tail, c.tail) || got.Input != c.input {
			t.Fatalf("%s: %+v %v", c.name, got, ok)
		}
		if calls := calls(t, log); !strings.HasSuffix(calls[len(calls)-1], "; capture-pane -p -t %7 -S -3") {
			t.Fatalf("%s: one call for the cursor and the rows: %q", c.name, calls)
		}
	}
	if _, ok := atH.RunNow("not-a-pane", 3); ok {
		t.Fatal("a handle that is not a pane is not read")
	}
}
