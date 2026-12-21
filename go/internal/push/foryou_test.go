package push

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/stream"
)

func opened(kind, id, asks string, agent any, title string, count int) stream.Entry {
	notice := map[string]any{"id": kind + ":" + id, "kind": asks, "title": "Decide · harbor", "body": "bob: " + title, "silent": false}
	return stream.Entry{Topic: "for_you", Type: "for_you.opened", Title: title,
		Data: map[string]any{"item": map[string]any{"kind": kind, "id": id, "agent": agent, "title": title, "asks": asks}, "count": count, "notice": notice}}
}

func TestProposalSubjectIsCarriedInsideTheSealedNotice(t *testing.T) {
	r := newRig(t)
	r.phone(t, "a", "")
	for _, kind := range []string{"proposal", "prompt"} {
		for _, subject := range []string{"notice-digest", ""} {
			entry := opened(kind, "7", "allow", "bob", "A change", 1)
			if subject != "" {
				entry.Data.(map[string]any)["notice"].(map[string]any)["subject"] = subject
			}
			note, ok := ForYouNote(entry)
			if !ok {
				t.Fatalf("%s has no note", kind)
			}
			push := r.notify(t, note)[0]
			opened, err := r.open(t, "handline notice v1 hash-a", push)
			if err != nil || opened["ask"] != "allow" {
				t.Fatalf("%s: opened %v (%v)", kind, opened, err)
			}
			var want any
			if kind == "proposal" && subject != "" {
				want = subject
			}
			if got, present := opened["subject"]; got != want || present != (want != nil) {
				t.Errorf("%s with %q: sealed subject %v, want %v", kind, subject, got, want)
			}
			if _, exposed := push["subject"]; exposed {
				t.Errorf("%s: subject was visible outside the sealed payload", kind)
			}
		}
	}
}

func closed(kind, id string, count int) stream.Entry {
	return stream.Entry{Topic: "for_you", Type: "for_you.closed", Data: map[string]any{"kind": kind, "id": id, "count": count}}
}

// An item that joins is shown as its notice says, the notice id its collapse id and the item what a tap opens; one whose kind is
// switched off (no notice) is a badge update alone. One that leaves is a silent badge update carrying the id it withdraws. A done
// notice is shown with no sound, its task what a tap opens. Another event is no note.
func TestForYouNoteOfEachEvent(t *testing.T) {
	off := opened("task", "7", "decide", "bob", "Ship the build?", 3)
	delete(off.Data.(map[string]any), "notice")
	withdrawn := closed("comment", "12", 2)
	withdrawn.Data.(map[string]any)["withdraw"] = "task:7"
	done := stream.Entry{Topic: "for_you", Type: "for_you.notice", Agent: "p1", Data: map[string]any{"count": 2,
		"notice": map[string]any{"id": "task:9", "kind": "done", "title": "Done · handline", "body": "ui: One board", "silent": true}}}
	for name, c := range map[string]struct {
		e    stream.Entry
		want Note
		ok   bool
	}{
		"opened": {opened("task", "7", "decide", "bob", "Ship the build?", 3),
			Note{Title: "Decide · harbor", Body: "bob: Ship the build?", Data: map[string]string{"kind": "task", "id": "7", "ask": "decide"}, ID: "task:7", Badge: 3}, true},
		"switched off": {off, Note{Badge: 3, Silent: true}, true},
		"closed":       {closed("task", "7", 2), Note{Badge: 2, Silent: true}, true},
		"withdrawn":    {withdrawn, Note{Badge: 2, Silent: true, Withdraw: "task:7"}, true},
		"done": {done, Note{Title: "Done · handline", Body: "ui: One board", Data: map[string]string{"kind": "task", "id": "9", "ask": "done"}, ID: "task:9",
			Badge: 2, Quiet: true, Person: "p1"}, true},
		"other": {stream.Entry{Topic: "tasks", Type: "task.created", Data: map[string]any{"count": 1}}, Note{}, false},
	} {
		if got, ok := ForYouNote(c.e); ok != c.ok || !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %+v %v, want %+v", name, got, ok, c.want)
		}
	}
}

// Tee appends every event and leaves the note of only the for_you ones it appended; with the queue full it logs and the append still
// succeeds.
func TestTeeQueuesOnlyAppendedForYouEventsAndNeverWaits(t *testing.T) {
	var logged []string
	s := New(nil, nil)
	s.Log = func(format string, args ...any) { logged = append(logged, fmt.Sprintf(format, args...)) }
	appended, fail := 0, false
	tee := s.Tee(func(stream.Entry) (*stream.Event, error) {
		if fail {
			return nil, errors.New("disk full")
		}
		appended++
		return &stream.Event{}, nil
	})
	for _, e := range []stream.Entry{{Topic: "tasks", Type: "task.created"}, {Topic: "for_you", Type: "for_you.changed"}, closed("task", "7", 4)} {
		if _, err := tee(e); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.notes) != 1 || (<-s.notes).Badge != 4 {
		t.Fatal("only the for_you event with a note is queued")
	}
	fail = true
	if _, err := tee(closed("task", "8", 0)); err == nil || len(s.notes) != 0 {
		t.Fatalf("an event that was not appended is not queued: %v", err)
	}
	fail = false
	for range queued + 1 {
		if _, err := tee(closed("task", "9", 0)); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.notes) != queued || appended != 3+queued+1 {
		t.Fatalf("a full queue still appends: %d %d", len(s.notes), appended)
	}
	if len(logged) != 1 || !strings.Contains(logged[0], "queue is full") {
		t.Errorf("logged: %q", logged)
	}
}
