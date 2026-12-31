package runner

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/relay"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

func TestHeartbeatKeepsUpdatedRelayKeysAndAbsentKeepsThem(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	first := relay.EncodeKey(make([]byte, 32))
	other := make([]byte, 32)
	other[0] = 1
	second := relay.EncodeKey(other)
	master := joined.Master{Addrs: []string{"127.0.0.1:1"}, Token: "test-token", Keys: []string{first}}
	if err := joined.Keep(home, master); err != nil {
		t.Fatal(err)
	}
	r, err := Start(Config{Home: home, Master: master, Term: &fakeTerm{}, Tokens: &fakeTokens{kept: map[string]int{}}, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	mock := &launchMaster{answers: make(chan []byte, 2), launch: map[string]any{"relay_keys": []string{first, second}}}
	link := rpc.NewLink(mock, nil)
	go func() { _ = link.Run(time.Minute) }()
	defer close(mock.answers)
	r.mu.Lock()
	r.link = link
	r.seenAt = time.Now().Add(-time.Hour)
	r.mu.Unlock()
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	if unseen := r.masterUnseenFor(); unseen > time.Minute {
		t.Fatalf("an answered heartbeat did not count as the main computer seen: unseen for %s", unseen)
	}
	check := func() {
		t.Helper()
		kept, ok := joined.Of(home)
		r.mu.Lock()
		inMemory := slices.Clone(r.cfg.Master.Keys)
		r.mu.Unlock()
		if !ok || !slices.Equal(kept.Keys, []string{first, second}) || !slices.Equal(inMemory, kept.Keys) {
			t.Fatalf("the heartbeat did not keep the same keys on disk and in memory")
		}
	}
	check()
	mock.launch = map[string]any{}
	if err := r.SendBeat(); err != nil {
		t.Fatal(err)
	}
	check()
	r.mu.Lock()
	r.link = nil
	r.mu.Unlock()
}

func TestObeyKeepsNewerKeysAndClusterThanItsSnapshot(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	first := relay.EncodeKey(make([]byte, 32))
	other := make([]byte, 32)
	other[0] = 1
	second := relay.EncodeKey(other)
	initial := joined.Master{Addrs: []string{"old:1"}, Token: "test-token", Number: 1, Cluster: "Old", Keys: []string{first}}
	if err := joined.Keep(home, initial); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home, Master: initial, Log: t.Logf}}
	r.keepRelayKeys([]any{first, second})
	r.keepCluster("New")
	stale := initial
	stale.Addrs, stale.Number = []string{"new:2"}, 2
	r.obey(stale)
	kept, ok := joined.Of(home)
	if !ok || kept.First() != "new:2" || kept.Number != 2 || kept.Cluster != "New" || !slices.Equal(kept.Keys, []string{first, second}) {
		t.Fatal("obey did not preserve the newer fields in the joined record")
	}
	if !reflect.DeepEqual(r.master(), kept) {
		t.Fatal("the in-memory and kept master differ")
	}
}

func TestARejoinIsNotOverwrittenByOldRunnerUpdates(t *testing.T) {
	t.Setenv("HANDLINE_AGENT", "")
	t.Setenv("HANDLINE_TEST_ROOT", t.TempDir())
	home := t.TempDir()
	first := relay.EncodeKey(make([]byte, 32))
	other := make([]byte, 32)
	other[0] = 1
	second := relay.EncodeKey(other)
	old := joined.Master{Addrs: []string{"old:1"}, Token: "old-test-token", Keys: []string{first}}
	rejoined := joined.Master{Addrs: []string{"joined:2"}, Token: "new-test-token", Keys: []string{second}}
	if err := joined.Keep(home, rejoined); err != nil {
		t.Fatal(err)
	}
	r := &Runner{cfg: Config{Home: home, Master: old, Log: t.Logf}}
	r.keepRelayKeys([]any{second})
	r.keepCluster("Old runner")
	r.obey(joined.Master{Addrs: []string{"another:3"}})
	kept, ok := joined.Of(home)
	if !ok || !reflect.DeepEqual(kept, rejoined) {
		t.Fatal("the old runner overwrote the replacement join")
	}
	if err := joined.Forget(home); err != nil {
		t.Fatal(err)
	}
	r.keepPlace(map[string]any{"server": "https://account.test", "device": "test-device", "key": "test-key"})
	if _, ok := accountsrv.Load(home); ok {
		t.Fatal("the old runner kept a relay place after its join was removed")
	}
}
