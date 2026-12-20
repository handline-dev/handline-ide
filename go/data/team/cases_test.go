package team

import (
	"os"
	"testing"
)

func TestCasesListTheFixtureByNameTitleAndLineAndSkipTheReadme(t *testing.T) {
	restore := UseCases(os.DirFS("testdata/cases"))
	got := Cases()
	if len(got) != 1 {
		t.Fatalf("one case: %+v", got)
	}
	c := got[0]
	if c.Name != "two-repos" || c.Title != "Two repos, one reviewer" || c.Line != "Two repositories with daily fixes, and a reviewer that reads each change." {
		t.Errorf("%+v", c)
	}
	if one, ok := CaseNamed("two-repos"); !ok || one.Text == "" {
		t.Errorf("named: %+v %v", one, ok)
	}
	if _, ok := CaseNamed("nope"); ok {
		t.Error("an unknown name is no case")
	}
	restore()
	for _, c := range Cases() {
		if c.Name == "README" {
			t.Error("the shipped README is not a case")
		}
	}
}
