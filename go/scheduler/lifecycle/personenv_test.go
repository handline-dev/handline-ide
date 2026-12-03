package lifecycle

import (
	"testing"

	"github.com/handline/handline/go/kit/paths"
)

func TestASessionLaunchedAfterASetHasThePersonsVariablesButNotOverHandlinesOwn(t *testing.T) {
	r := newLaunchRig(t)
	key, err := paths.AgentKeyIn(r.l.Q, "ann")
	if err != nil || key == "" {
		t.Fatalf("ann: %q %v", key, err)
	}
	for _, row := range [][3]string{{"cluster", "", "1"}, {"agent", key, "2"}} {
		if _, err := r.l.Q.Exec("INSERT INTO env_values(scope, target, name, value) VALUES(?, ?, 'PORT', ?)", row[0], row[1], row[2]); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.l.Q.Exec(`INSERT INTO env_values(scope, target, name, value) VALUES('cluster', '', 'HANDLINE_ACCOUNT', 'x')`); err != nil {
		t.Fatal(err)
	}
	_, env, err := r.build("ann", nil, true, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["PORT"] != "2" || env["HANDLINE_ACCOUNT"] != "main" {
		t.Fatalf("env: PORT=%q HANDLINE_ACCOUNT=%q", env["PORT"], env["HANDLINE_ACCOUNT"])
	}
}
