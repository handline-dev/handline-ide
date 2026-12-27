package browser

import (
	"slices"
	"testing"
)

func TestChromeStartsWithNoCloneOfItsOwnApp(t *testing.T) {
	for _, show := range []bool{false, true} {
		if args := launchArgs("p", show); !slices.Contains(args, "--disable-features=MacAppCodeSignClone") {
			t.Errorf("show=%v: %v", show, args)
		}
	}
}
