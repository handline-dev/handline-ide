package nodes

import "testing"

func TestNewerComparesReleasesAndNothingElse(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"0.1.517", "0.1.516+1a2b3c4", true},
		{"0.1.517-canary.1", "0.1.516", true},
		{"0.1.516", "0.1.516+1a2b3c4", false},
		{"0.1.10", "0.1.9", true},
		{"0.2", "0.1.999", true},
		{"0.1.516", "0.1.517", false},
		{"0.1.517", "1a2b3c4", false},
		{"", "0.1.1", false},
		{"0.1.x", "0.1.1", false},
		{"0.1.-1", "0.1.1", false},
		{"1234567", "0.1.1", false},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v", c.a, c.b, got)
		}
	}
}

func TestReleaseIsTheVersionWithoutItsBuildStamp(t *testing.T) {
	for v, want := range map[string]string{"0.1.547+3fcfd009": "0.1.547", "0.1.547": "0.1.547", "1a2b3c4": "", "": "", "v1": ""} {
		if got := Release(v); got != want {
			t.Errorf("Release(%q) = %q, want %q", v, got, want)
		}
	}
}
