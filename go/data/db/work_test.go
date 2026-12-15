package db

import "testing"

func TestATestFileIsToldByItsFolderOrName(t *testing.T) {
	for p, want := range map[string]bool{"apps/web/test/app.test.tsx": true, "packages/x/src/a.spec.ts": true, "go/a/b_test.go": true,
		"apps/web/src/__tests__/a.tsx": true, "apps/web/src/latest.tsx": false, "apps/web/src/App.tsx": false, "go/a/contest.go": false} {
		if TestPath(p) != want {
			t.Errorf("%s is a test: %v, want %v", p, !want, want)
		}
	}
}
