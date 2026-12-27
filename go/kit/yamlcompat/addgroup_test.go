package yamlcompat

import (
	"reflect"
	"testing"
)

func TestGroupOfOldAdds(t *testing.T) {
	in := []Pair{
		{"kind", "bundle"},
		{"i1.kind", "team"}, {"i1.team", "keep"},
		{"i2.kind", "add"}, {"i2.team", "Server"}, {"i2.repo", "r"},
		{"i3.kind", "add"}, {"i3.team", "old"}, {"i3.group", "new"},
		{"i4.kind", "add"}, {"i4.myteam", "x"},
	}
	want := []Pair{
		{"kind", "bundle"},
		{"i1.kind", "team"}, {"i1.team", "keep"},
		{"i2.kind", "add"}, {"i2.group", "Server"}, {"i2.repo", "r"},
		{"i3.kind", "add"}, {"i3.team", "old"}, {"i3.group", "new"},
		{"i4.kind", "add"}, {"i4.myteam", "x"},
	}
	if got := GroupOfOldAdds(in); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	got := GroupOfOldAdds([]Pair{{"kind", "add"}, {"team", "Server"}})
	if !reflect.DeepEqual(got, []Pair{{"kind", "add"}, {"group", "Server"}}) {
		t.Fatalf("single: %v", got)
	}
	if got := GroupOfOldAdds([]Pair{{"kind", "team"}, {"team", "Server"}}); got[1].Key != "team" {
		t.Fatalf("team kind changed: %v", got)
	}
}
