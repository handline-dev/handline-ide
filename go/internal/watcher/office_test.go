package watcher

import (
	"strings"
	"testing"
)

func TestAnOfficeAtANewVersionIsToldOnceWithWhoChangedItAndWhy(t *testing.T) {
	d, l := rig(t)
	w := &Office{}
	told := func() []string {
		if err := w.Scan(d, l.Append); err != nil {
			t.Fatal(err)
		}
		got, err := l.Since(0, []string{"office"}, "", 100)
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range got {
			out = append(out, e.Type+" "+string(e.Data))
		}
		return out
	}
	exec(t, d, `INSERT INTO office_layouts(workspace, offered) VALUES(3, '{}')`)
	exec(t, d, `INSERT INTO office_layouts(workspace, version, layout) VALUES(1, 2, '{}')`)
	if got := told(); len(got) != 0 {
		t.Fatalf("a first look told %v", got)
	}
	exec(t, d, `INSERT INTO office_layouts(workspace, offered) VALUES(2, '{}')`)
	if got := told(); len(got) != 1 || !strings.HasPrefix(got[0], "office.changed ") ||
		!strings.Contains(got[0], `"workspace":"w2"`) || !strings.Contains(got[0], `"version":0`) {
		t.Fatalf("a first offer: %v", got)
	}
	if got := told(); len(got) != 1 {
		t.Fatalf("a repeat scan after a first offer: %v", got)
	}
	exec(t, d, `UPDATE office_layouts SET version = 3, change = 9, by = 'a2', said = 'the sofa by the window' WHERE workspace = 1`)
	got := told()
	if len(got) != 2 || !strings.HasPrefix(got[1], "office.changed ") || !strings.Contains(got[1], `"workspace":"w1"`) ||
		!strings.Contains(got[1], `"change":9`) || !strings.Contains(got[1], `"said":"the sofa by the window"`) {
		t.Fatalf("%v", got)
	}
	exec(t, d, `UPDATE office_layouts SET version = 4, change = NULL, aside = layout, layout = NULL WHERE workspace = 1`) // a reset
	if got := told(); len(got) != 3 || !strings.Contains(got[2], `"change":null`) || !strings.Contains(got[2], `"aside":true`) {
		t.Fatalf("a reset: %v", got)
	}
}
