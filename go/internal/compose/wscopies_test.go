package compose

import (
	"testing"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/internal/taskmove"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

type copyTestRemote struct{ release chan struct{} }

func (r copyTestRemote) Name() string { return "remote" }
func (r copyTestRemote) Project(op string, _ map[string]any, _ time.Duration) (map[string]any, error) {
	if op == "make" {
		return map[string]any{"top": "/copy", "made": true}, nil
	}
	if op == "clone" {
		<-r.release
	}
	return map[string]any{}, nil
}

func TestFinishedMoveCopiesAndWakesWithoutTick(t *testing.T) {
	p, _ := rig(t)
	for _, query := range []sqltext.SQL{
		`INSERT INTO workspaces(id, name, folder, added_folders, created_at, machine, origins) VALUES(987, 'copy-test', '/source', '[]', 1, 'main', '{"/source":"https://example.com/repo.git"}')`,
		`INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(987, 987, 'copy-test', 'p1', 1)`,
		`INSERT INTO tasks(id, title, owner, opened_by, created_at, device) VALUES(987, 'work', 'a987', 'p1', 1, 'remote')`,
	} {
		storetest.Exec(t, p.db, query)
	}
	cfg := cfgOf(p)
	cfg.Nodes = &nodes.Registry{Self: "main", DB: p.db}
	copier := p.workspaceCopies(cfg)
	remote := copyTestRemote{release: make(chan struct{})}
	copier.Machine = func(string) (projectdir.Remote, error) { return remote, nil }
	ports := taskMovePorts{p: p, cfg: cfg}
	ports.Finished(taskmove.Plan{}, taskwrites.DeviceMoved{Holder: "a987"})
	p.acts.Take()
	close(remote.release)
	select {
	case <-p.acts.Ready():
	case <-time.After(5 * time.Second):
		t.Fatal("copy did not wake agent")
	}
	deadline := time.After(5 * time.Second)
	for {
		for _, agent := range p.acts.Take() {
			if agent == "a987" && copier.Holds(987, "remote") {
				return
			}
		}
		select {
		case <-p.acts.Ready():
		case <-deadline:
			t.Fatal("copy did not wake its agent")
		}
	}
}
