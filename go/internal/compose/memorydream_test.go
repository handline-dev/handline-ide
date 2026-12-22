package compose

import (
	"os"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/sessiontoken"
)

func TestMemoryDreamSkipsAFolderSharedWithALiveTemp(t *testing.T) {
	database := storetest.Open(t)
	home := t.TempDir()
	p := &Parts{db: database, home: home}
	storetest.Exec(t, database, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p1', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(2, 1, 'temp', 'p1', 1, 'a1')")
	release, err := p.idleMemory("a1", nil)
	if err != nil || release == nil {
		t.Fatalf("unused folder could not be held: %v", err)
	}
	release()
	tokens := sessiontoken.New(home)
	if !tokens.Record("a2", os.Getpid()) {
		t.Fatal("temp session not recorded")
	}
	if release, err := p.idleMemory("a1", nil); err != nil || release != nil {
		if release != nil {
			release()
		}
		t.Fatalf("folder with a live temp was offered for maintenance: %v", err)
	}
}
