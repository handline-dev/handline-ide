package chatcontinue

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/storetest"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/taskboard/handoff"
	"github.com/handline/handline/go/taskboard/rulesfold"
)

type rig struct {
	*Env
	prompts  []string
	restarts []bool
	refuse   string
	pages    []string
}

func newRig(t *testing.T) *rig {
	t.Helper()
	home := t.TempDir()
	conn, err := storetest.OpenAt(t, filepath.Join(home, "db.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	r := &rig{pages: []string{strings.Repeat("you: build the thing\n", 20), strings.Repeat("agent: it is built\n", 20)}}
	r.Env = &Env{DB: conn, Handoff: &handoff.Env{DB: conn, Home: home, Now: func() time.Time { return time.Unix(1_800_000_000, 0) }},
		Read: func(machine, id string, page int) (Page, error) {
			if id == "nosuchid" {
				return Page{}, rpc.BadParam("no chat has that id", "id")
			}
			if id == "broken00" {
				return Page{}, errors.New("disk read failed")
			}
			return Page{ID: id, Tool: "claude", Folder: "/people/own", Title: "build the thing", Text: r.pages[page-1], Pages: len(r.pages)}, nil
		},
		Model: func(string) (rulesfold.Model, bool) {
			return func(_ context.Context, prompt, _ string) ([]byte, error) {
				r.prompts = append(r.prompts, prompt)
				return []byte(`{"note":"(1) none\n(2) the thing is built in /people/own\nnext: none\nSlowed: none"}`), nil
			}, true
		},
		Restart: func(agent string, person bool) (bool, string, error) {
			r.restarts = append(r.restarts, person)
			if r.refuse != "" {
				return false, r.refuse, nil
			}
			return true, "restarted as a new conversation", nil
		}}
	return r
}

func record(t *testing.T, r *rig) string {
	t.Helper()
	got, err := db.GetHandoff(r.DB, "ann")
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestContinueWritesANoteFromTheChatAndRestartsFresh(t *testing.T) {
	r := newRig(t)
	res, ok, said, err := r.Continue("ann", "abcd1234", "", askedByPerson)
	if err != nil || !ok || !res.Note {
		t.Fatalf("res %+v ok %v said %q err %v", res, ok, said, err)
	}
	got := record(t, r)
	for _, want := range []string{"# handoff · ann", `taking over the person's claude chat abcd1234: "build the thing"`, "the thing is built",
		"hl chats read abcd1234 --page N", "2 pages", "the person's own folder"} {
		if !strings.Contains(got, want) {
			t.Errorf("record lacks %q:\n%s", want, got)
		}
	}
	if len(r.restarts) != 1 || !r.restarts[0] || !strings.Contains(r.prompts[0], "you: build the thing") || !strings.Contains(r.prompts[0], "agent: it is built") {
		t.Errorf("restarts %v, prompt %q", r.restarts, r.prompts)
	}
	if id, payload, found, _ := db.LastEvent(r.DB, "ann", EventKind); !found || id == 0 || payload["outcome"] != "note" || payload["chat"] != "abcd1234" {
		t.Errorf("event %v %v %v", id, payload, found)
	}
}

func TestContinueFallsBackWhenNoNoteCanBeMade(t *testing.T) {
	for name, tweak := range map[string]func(*rig){
		"fold failed": func(r *rig) {
			r.Model = func(string) (rulesfold.Model, bool) {
				return func(context.Context, string, string) ([]byte, error) { return nil, errors.New("claude: exit 1") }, true
			}
		},
		"no account": func(r *rig) { r.Model = func(string) (rulesfold.Model, bool) { return nil, false } },
		"too little": func(r *rig) { r.pages = []string{"you: hi\n"} },
		"unreadable": func(r *rig) {},
		"empty note": func(r *rig) {
			r.Model = func(string) (rulesfold.Model, bool) {
				return func(context.Context, string, string) ([]byte, error) { return []byte(`{"note":"  "}`), nil }, true
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newRig(t)
			tweak(r)
			id := "abcd1234"
			if name == "unreadable" {
				id = "broken00"
			}
			res, ok, _, err := r.Continue("ann", id, "", askedByPerson)
			if err != nil || !ok || res.Note {
				t.Fatalf("res %+v ok %v err %v", res, ok, err)
			}
			got := record(t, r)
			for _, want := range []string{"No note could be made from the chat", "hl chats read " + id, "hl chats search"} {
				if !strings.Contains(got, want) {
					t.Errorf("record lacks %q:\n%s", want, got)
				}
			}
			if _, payload, _, _ := db.LastEvent(r.DB, "ann", EventKind); payload["outcome"] != "fallback" {
				t.Errorf("event %v", payload)
			}
		})
	}
}

func TestContinueRefusesAChatNoOneHasAndLeavesTheAgentAlone(t *testing.T) {
	r := newRig(t)
	if _, ok, _, err := r.Continue("ann", "nosuchid", "", askedByPerson); err == nil || ok || len(r.restarts) != 0 || record(t, r) != "" {
		t.Fatalf("ok %v err %v restarts %v record %q", ok, err, r.restarts, record(t, r))
	}
}

func TestContinueKeepsAWaitingRecordUnderTheNewOneAndPutsItBackWhenTheRestartIsRefused(t *testing.T) {
	r := newRig(t)
	if err := db.SetHandoff(r.DB, "ann", "old record"); err != nil {
		t.Fatal(err)
	}
	r.refuse = "it is mid-turn"
	if _, ok, said, err := r.Continue("ann", "abcd1234", "", askedByPerson); err != nil || ok || said != "it is mid-turn" {
		t.Fatalf("ok %v said %q err %v", ok, said, err)
	}
	if got := record(t, r); got != "old record" {
		t.Errorf("record after a refusal = %q", got)
	}
	if _, payload, found, _ := db.LastEvent(r.DB, "ann", EventKind); found {
		t.Errorf("an event for a takeover that did not happen: %v", payload)
	}
	r.refuse = ""
	if _, ok, _, err := r.Continue("ann", "abcd1234", "", askedByPerson); err != nil || !ok {
		t.Fatal(ok, err)
	}
	if got := record(t, r); !strings.Contains(got, "the handoff that was waiting before:\nold record") {
		t.Errorf("record = %q", got)
	}
}

func TestContinueForAnAgentRestartsAfterItAnswers(t *testing.T) {
	r := newRig(t)
	var later []func()
	r.Later = func(fn func()) { later = append(later, fn) }
	_, ok, said, err := r.Continue("ann", "abcd1234", "", askedByAgent)
	if err != nil || !ok || len(r.restarts) != 0 || len(later) != 1 || !strings.Contains(said, "once its turn ends") {
		t.Fatalf("ok %v said %q err %v restarts %v later %d", ok, said, err, r.restarts, len(later))
	}
	later[0]()
	if len(r.restarts) != 1 || r.restarts[0] {
		t.Errorf("restarts %v", r.restarts)
	}
}

func TestLongChatIsReadFromItsLastPagesAndSaysWhatIsLeftOut(t *testing.T) {
	r := newRig(t)
	big := strings.Repeat("x", InputMax/2+1)
	r.pages = []string{"first page " + big, "second page " + big, "third page " + big}
	if _, ok, _, err := r.Continue("ann", "abcd1234", "", askedByPerson); err != nil || !ok {
		t.Fatal(ok, err)
	}
	p := r.prompts[0]
	if strings.Contains(p, "first page") || strings.Contains(p, "second page") || !strings.Contains(p, "third page") || !strings.Contains(p, "(pages 1 to 2 are left out)") {
		t.Errorf("prompt kept the wrong pages: %.200q", p)
	}
}

func TestEveryRecordEndsWithWhereTheChatIsAndTheReadCommand(t *testing.T) {
	r := newRig(t)
	if _, _, _, err := r.Continue("ann", "abcd1234", "other-node", askedByPerson); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(record(t, r)), "\n")
	if n := len(lines); n < 2 || !strings.HasPrefix(lines[n-2], "the chat: claude abcd1234 in /people/own") || !strings.Contains(lines[n-1], "`hl chats read abcd1234 --machine other-node --page N`") {
		t.Errorf("last lines %q", lines)
	}
}
