package taskwrites

import (
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// An owner's comment is kept in the protected store, which a test keeps under its own root and writes as the daemon does: not as an
// agent's session.
func TestMain(m *testing.M) {
	storetest.Main(m, []string{"HANDLINE_AGENT", "HANDLINE_TERMINAL"}, nil)
}
