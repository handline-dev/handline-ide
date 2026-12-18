package secrets

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

// A short value is masked whole, a short line of a multi-line one is left as ordinary output, and a secret whose file is gone or was set
// again since the run started leaves nothing to mask with, so no row is shown.
func TestMaskedMasksWholeValuesAndShowsNothingItCannotMask(t *testing.T) {
	dir := t.TempDir()
	pin, pem := filepath.Join(dir, "pin"), filepath.Join(dir, "pem")
	if os.WriteFile(pin, []byte("4711"), 0o600) != nil || os.WriteFile(pem, []byte("-----\nabcdefgh\n-----"), 0o600) != nil {
		t.Fatal("cannot write the secrets")
	}
	now := time.Now().Unix()
	got := Masked([]string{"pin 4711", "-----", "abcdefgh"}, map[string]string{"PIN": pin, "PEM": pem}, now)
	if want := []string{"pin [secret PIN]", "-----", "[secret PEM]"}; !slices.Equal(got, want) {
		t.Fatalf("%q", got)
	}
	for _, c := range []struct {
		files map[string]string
		since int64
		name  string
	}{{map[string]string{"PIN": pin, "GONE": filepath.Join(dir, "gone")}, now, "GONE"}, {map[string]string{"PIN": pin}, now - 60, "PIN"}} {
		got = Masked([]string{"pin 4711"}, c.files, c.since)
		if len(got) != 1 || got[0] != "[output not shown: secret "+c.name+" could not be masked]" {
			t.Fatalf("%q", got)
		}
	}
}
