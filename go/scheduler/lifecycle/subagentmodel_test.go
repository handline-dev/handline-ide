package lifecycle

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/kit/paths"
)

// The launch hands the vendor a subagent model only when one is set: every agent's, and an agent's own over it; inherit hands none.
func TestTheLaunchHandsTheSubagentModelTheSettingSays(t *testing.T) {
	r := newLaunchRig(t)
	sub := func() (string, bool) {
		t.Helper()
		_, env, err := r.build("ann", nil, false, "main")
		if err != nil {
			t.Fatal(err)
		}
		v, has := env["SUBAGENT_MODEL"]
		return v, has
	}
	global := func(v string) {
		t.Helper()
		path := paths.ConfigFile(r.l.Home)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte("subagent_model: "+v+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if v, has := sub(); has {
		t.Fatal("unset hands none:", v)
	}
	global("inherit")
	if v, has := sub(); has {
		t.Fatal("inherit hands none:", v)
	}
	global("sonnet")
	if v, _ := sub(); v != "sonnet" {
		t.Fatal("every agent's model:", v)
	}
	teamtest.Set(t, r.l.Home, "ann", "subagent_model", "haiku")
	if v, _ := sub(); v != "haiku" {
		t.Fatal("the agent's own model is over every agent's:", v)
	}
	teamtest.Set(t, r.l.Home, "ann", "subagent_model", "inherit")
	if v, has := sub(); has {
		t.Fatal("the agent's own inherit is over every agent's model:", v)
	}
	teamtest.Set(t, r.l.Home, "ann", "subagent_model", nil)
	if v, _ := sub(); v != "sonnet" {
		t.Fatal("an agent with none of its own follows every agent's again:", v)
	}
}
