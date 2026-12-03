package lifecycle

import (
	"slices"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/secrets"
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

func TestASessionLaunchedAfterASecretIsSetHasItAndCannotReadItsFolder(t *testing.T) {
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	r := newLaunchRig(t)
	key, _ := paths.AgentKeyIn(r.l.Q, "ann")
	s := secrets.New(r.l.Home)
	if err := s.Set(secrets.Agent, key, "API_TOKEN", "v1"); err != nil {
		t.Fatal(err)
	}
	_, env, err := r.build("ann", nil, true, "main")
	if err != nil {
		t.Fatal(err)
	}
	if env["API_TOKEN"] != "v1" {
		t.Fatalf("API_TOKEN=%q", env["API_TOKEN"])
	}
	c, err := r.l.Confinement("ann", "", fakeDriver{vendor: "claude"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(c.Hide, s.Folder()) {
		t.Fatalf("hidden: %v", c.Hide)
	}
}
