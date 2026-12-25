package daemon

import (
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/storetest"
)

// A home with no board starts with the install-wide sandbox on; a home that had a board keeps what it had, and a value the founder
// already set is not touched.
func TestOnlyANewInstallStartsWithTheSandboxOn(t *testing.T) {
	for _, c := range []struct {
		name         string
		board        bool
		before, want string
	}{
		{"new install", false, "", "on"},
		{"new install with the switch off", false, "off", "off"},
		{"existing install", true, "", ""},
	} {
		home := t.TempDir()
		t.Setenv("HANDLINE_HOME", home)
		t.Setenv("HANDLINE_AGENT", "")
		cfg := Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Log: func(string, ...any) {}}
		kept := protected.New(home)
		if c.before != "" {
			if err := kept.Put("switches", "sandbox_default", c.before); err != nil {
				t.Fatal(err)
			}
		}
		if c.board {
			if err := storetest.Seed(cfg.DBFile); err != nil {
				t.Fatal(err)
			}
		}
		db, serving, err := openBoard(cfg)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		db.Close()
		serving.Release()
		if got, _ := kept.Get("switches", "sandbox_default"); got != c.want {
			t.Errorf("%s: sandbox_default %q, want %q", c.name, got, c.want)
		}
	}
}
