package memorydream

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

func TestMemoryDreamSelectsIdleChangedFoldersOnceADay(t *testing.T) {
	database := storetest.Open(t)
	storetest.Exec(t, database, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p1', 1), (2, 1, 'helper', 'p1', 1), (3, 1, 'reader', 'p1', 1)")
	home := t.TempDir()
	for _, agent := range []string{"a1", "a2", "a3"} {
		folder := filepath.Join(home, "agents", agent, "memory")
		if err := os.MkdirAll(folder, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(folder, "topic.md"), []byte("---\ntype: project\n---\nA project fact.\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		hook := "Short"
		if agent == "a3" {
			hook = "Longer than the other candidate"
		}
		if err := os.WriteFile(filepath.Join(folder, indexName), []byte("- [Topic](topic.md) — "+hook+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	now := time.Now()
	calls := 0
	daily := Daily{
		DB: database, Home: home, Log: t.Logf, Now: func() time.Time { return now },
		Context: func(string) (string, string, error) { return "role", "canon", nil },
		Idle: func(agent string) (func(), error) {
			if agent == "a1" {
				return nil, nil
			}
			return func() {}, nil
		},
		Model: func(owner string) (rulesfold.Model, bool) {
			if owner != "p1" {
				t.Fatalf("unexpected account owner %q", owner)
			}
			return func(_ context.Context, message, _ string) ([]byte, error) {
				calls++
				var got []material
				if err := json.Unmarshal([]byte(strings.TrimPrefix(message, prompt+"\n")), &got); err != nil {
					t.Fatal(err)
				}
				switch {
				case calls == 1 && (len(got) != 2 || got[0].Agent != "a3" || got[1].Agent != "a2"):
					t.Fatalf("wanted largest idle folder first: %+v", got)
				case calls == 2 && (len(got) != 1 || got[0].Agent != "a2"):
					t.Fatalf("wanted only the changed folder: %+v", got)
				}
				var plans []plan
				for _, folder := range got {
					plans = append(plans, plan{Agent: folder.Agent, Index: "- [Topic](topic.md) — Short", Actions: []action{
						{File: "topic.md", Operation: "keep", Reason: "useful", Evidence: "project fact"},
					}})
				}
				return json.Marshal(map[string]any{"plans": plans})
			}, true
		},
	}
	if err := daily.Run(context.Background(), "p1"); err != nil || calls != 1 {
		t.Fatalf("first dream called the model %d times, err %v", calls, err)
	}
	if err := os.WriteFile(filepath.Join(home, "agents", "a2", "memory", "topic.md"), []byte("Different project info."), 0o600); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Hour)
	if err := daily.Run(context.Background(), "p1"); err != nil || calls != 1 {
		t.Fatalf("same-day dream called the model %d times, err %v", calls, err)
	}
	now = now.Add(23 * time.Hour)
	if err := daily.Run(context.Background(), "p1"); err != nil || calls != 2 {
		t.Fatalf("next-day dream called the model %d times, err %v", calls, err)
	}
	now = now.Add(24 * time.Hour)
	if err := daily.Run(context.Background(), "p1"); err != nil || calls != 2 {
		t.Fatalf("unchanged dream called the model %d times, err %v", calls, err)
	}
}

func TestMemoryDreamRejectsUncoveredFilesBadLinksAndLostOwnerFacts(t *testing.T) {
	input := material{Files: []topic{{Name: "fact.md", Meta: "metadata:\n  type: user", Body: "Owner fact.\n"}}}
	before := snapshot{files: []source{{name: "fact.md"}}}
	keep := action{File: "fact.md", Operation: "keep", Reason: "relevant", Evidence: "Owner fact."}
	archive := keep
	archive.Operation = "archive"
	for _, plan := range []plan{
		{},
		{Index: "- [Fact](missing.md) — Hook", Actions: []action{keep}},
		{Index: "- [Fact](../fact.md) — Hook", Actions: []action{keep}},
		{Actions: []action{archive}},
	} {
		if _, err := validate(input, before, plan); err == nil {
			t.Fatalf("accepted invalid plan: %+v", plan)
		}
	}
	input.Canon = "Owner fact.\n"
	if _, err := validate(input, before, plan{Actions: []action{archive}}); err != nil {
		t.Fatal(err)
	}
	input.Files[0].ReadOnly = true
	if _, err := validate(input, before, plan{Actions: []action{archive}}); err == nil {
		t.Fatal("archived a file too big for the model to read")
	}
}

func TestMemoryDreamResumesAMemoryFolderThatDoesNotFitOneBatch(t *testing.T) {
	database := storetest.Open(t)
	storetest.Exec(t, database, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p1', 1)")
	home := t.TempDir()
	folder := filepath.Join(home, "agents", "a1", "memory")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, file := range []string{"first.md", "second.md"} {
		if err := os.WriteFile(filepath.Join(folder, file), []byte(strings.Repeat("fact\n", budget/5/2)), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	daily := Daily{
		DB: database, Context: func(string) (string, string, error) { return "", "", nil },
		Idle: func(string) (func(), error) { return func() {}, nil },
	}
	current, err := daily.inspect(root, "a1")
	if err != nil {
		t.Fatal(err)
	}
	picked, err := daily.pick(root, candidate{person: "p1", agent: "a1", before: current}, nil)
	if err != nil || picked.next != 1 || len(picked.input.Files) != 1 || picked.input.Files[0].Name != "first.md" {
		t.Fatalf("expected one file in the first memory batch, got %d: %v", picked.next, err)
	}
	picked, err = daily.pick(root, candidate{person: "p1", agent: "a1", before: current, offset: picked.next}, nil)
	if err != nil || picked.next != 2 || len(picked.input.Files) != 1 || picked.input.Files[0].Name != "second.md" {
		t.Fatalf("expected the remaining memory in the next batch, got %d: %v", picked.next, err)
	}
}

func TestMemoryDreamAttemptFollowsTheAgentUntilTomorrow(t *testing.T) {
	database := storetest.Open(t)
	storetest.Exec(t, database, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Mia', 'member', 1)")
	storetest.Exec(t, database, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '/w', 1)")
	storetest.Exec(t, database, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(1, 1, 'lead', 'p1', 1)")
	now := time.Now()
	daily := Daily{DB: database, Now: func() time.Time { return now }}
	mark := team.MemoryDreamMark{Stamp: 11, Offset: 2}
	if err := team.SaveMemoryDreamMark(database, "a1", mark, now.Add(-48*time.Hour).Unix()); err != nil {
		t.Fatal(err)
	}
	picked := batch{candidate: candidate{agent: "a1", person: "p1"}}
	if claimed, err := daily.claim(context.Background(), "owner-one", "p1", []batch{picked}); err != nil || len(claimed) != 1 {
		t.Fatalf("first claim: %d folders %v", len(claimed), err)
	}
	if saved, _, err := team.ReadMemoryDreamMark(database, "a1"); err != nil || saved != mark {
		t.Fatalf("an attempted call moved the unfinished batch: %+v %v", saved, err)
	}
	storetest.Exec(t, database, "UPDATE agents SET owner = 'p2' WHERE id = 1")
	picked.person = "p2"
	if claimed, err := daily.claim(context.Background(), "owner-two", "p2", []batch{picked}); err != nil || len(claimed) != 0 {
		t.Fatalf("same-day claim after transfer: %d folders %v", len(claimed), err)
	}
	now = now.Add(24 * time.Hour)
	if claimed, err := daily.claim(context.Background(), "owner-two", "p2", []batch{picked}); err != nil || len(claimed) != 1 {
		t.Fatalf("next-day claim after transfer: %d folders %v", len(claimed), err)
	}
}

func TestMemoryDreamInterruptedPublicationLeavesTheOldIndexUsable(t *testing.T) {
	for _, fail := range []bool{true, false} {
		root, err := os.OpenRoot(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { root.Close() })
		oldIndex := "- [Fact](fact.md) — Older\n- [Gone](gone.md) — Old work\n"
		for name, body := range map[string]string{"fact.md": "old body", "gone.md": "archived body", indexName: oldIndex} {
			if err := root.WriteFile(name, []byte(body), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		before, err := scan(root)
		if err != nil {
			t.Fatal(err)
		}
		change := changes{rewrites: map[string]string{"fact.md": "new body"}, archive: []string{"gone.md"}, index: "- [Fact](fact.md) — New\n"}
		now := time.Now()
		failure := errors.New("index write interrupted")
		err = publish(root, before, change, now, func(from, to string) error {
			if fail && to == indexName {
				return failure
			}
			return root.Rename(from, to)
		})
		if fail && !errors.Is(err, failure) || !fail && err != nil {
			t.Fatalf("unexpected publish result: %v", err)
		}
		index := change.index
		if fail {
			index = oldIndex
		}
		got, err := root.ReadFile(indexName)
		if err != nil || string(got) != index {
			t.Fatalf("index unreadable after publish: %q %v", got, err)
		}
		for _, filename := range []string{"fact.md", "gone.md"} {
			_, err := root.ReadFile(filename)
			if filename == "gone.md" && !fail {
				if !errors.Is(err, fs.ErrNotExist) {
					t.Fatalf("archived topic still at the old path: %v", err)
				}
			} else if err != nil {
				t.Fatal(err)
			}
		}
		originals, err := fs.Glob(root.FS(), "archive/"+now.Format(time.DateOnly)+"/*/fact.md")
		if err != nil || len(originals) != 1 {
			t.Fatalf("original not archived: %v %v", originals, err)
		}
		if old, err := root.ReadFile(originals[0]); err != nil || string(old) != "old body" {
			t.Fatalf("original lost: %q %v", old, err)
		}
	}
}
