package team

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/handline/handline/go/kit/storetest"
)

// camel is a state's name as the drawing writes it: making_link is MakingLink.
func camel(s JoinState) string {
	var b strings.Builder
	for _, w := range strings.Split(string(s), "_") {
		b.WriteString(strings.ToUpper(w[:1]) + w[1:])
	}
	return b.String()
}

// The drawing in docs/design/people-workspaces.md is the steps the code takes, no more and no fewer.
func TestThePeopleDrawingIsTheSteps(t *testing.T) {
	doc, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "design", "people-workspaces.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, drawing, _ := strings.Cut(string(doc), "## A person joining and leaving")
	drawing, _, _ = strings.Cut(drawing, "```\n\n")
	var drawn []string
	for _, m := range regexp.MustCompile(`(?m)^\s+(\w+) --> (\w+):`).FindAllStringSubmatch(drawing, -1) {
		drawn = append(drawn, m[1]+" "+m[2])
	}
	var coded []string
	for step, to := range personSteps {
		coded = append(coded, camel(step.from)+" "+camel(to))
	}
	slices.Sort(drawn)
	slices.Sort(coded)
	drawn, coded = slices.Compact(drawn), slices.Compact(coded)
	if !slices.Equal(drawn, coded) {
		t.Fatalf("the drawing has %v\nthe steps are %v", drawn, coded)
	}
}

// Every state meets every event: it takes the step the table has, or is refused and stays where it was.
func TestEveryPersonStateMeetsEveryEvent(t *testing.T) {
	db := storetest.Open(t)
	for _, from := range PersonStates {
		for _, event := range PersonEvents {
			r, err := db.Exec("INSERT INTO people(display_name, role, created_at, join_state) VALUES('', 'member', 0, ?)", from)
			if err != nil {
				t.Fatal(err)
			}
			id, _ := r.LastInsertId()
			to, err := StepPerson(db, id, event, Step{Until: 99, Reason: "why", Now: 5, RetryAt: 7})
			want, ok := personSteps[personStep{from, event}]
			switch {
			case ok && (err != nil || to != want):
				t.Errorf("%s at %s: went to %q (%v), want %s", event, from, to, err, want)
			case !ok && (!errors.Is(err, ErrNoStep) || to != from):
				t.Errorf("%s at %s: got %q and %v, want a refusal that stays", event, from, to, err)
			}
			if got, _ := StateOf(db, id); got != to {
				t.Errorf("%s at %s: the row says %s, the step said %s", event, from, got, to)
			}
		}
	}
}

// Entering a state clears what belonged to the last one, and a step keeps what it is for.
func TestAPersonStepKeepsItsOwnAndClearsTheRest(t *testing.T) {
	db := storetest.Open(t)
	id, err := InvitePerson(db, "member", 1)
	if err != nil {
		t.Fatal(err)
	}
	step := func(event PersonEvent, with Step) {
		t.Helper()
		if _, err := StepPerson(db, id, event, with); err != nil {
			t.Fatalf("%s: %v", event, err)
		}
	}
	row := func() (reason string, until, retry, removed int64) {
		t.Helper()
		if err := db.QueryRow("SELECT COALESCE(join_reason, ''), COALESCE(invite_expires_at, 0), COALESCE(retry_at, 0), COALESCE(removed_at, 0) FROM people WHERE id = ?", id).
			Scan(&reason, &until, &retry, &removed); err != nil {
			t.Fatal(err)
		}
		return
	}
	step(EventLinkFailed, Step{Reason: "no server"})
	if reason, _, _, _ := row(); reason != "no server" {
		t.Fatalf("reason %q", reason)
	}
	step(EventTryAgain, Step{})
	step(EventLinkMade, Step{Until: 500})
	if reason, until, _, _ := row(); reason != "" || until != 500 {
		t.Fatalf("after the link: %q %d", reason, until)
	}
	step(EventRemove, Step{Now: 10})
	if _, until, retry, removed := row(); until != 0 || retry != 10 || removed != 10 {
		t.Fatalf("removing: until %d retry %d removed %d", until, retry, removed)
	}
	step(EventRemovalRetry, Step{Reason: "refused", RetryAt: 70})
	if reason, _, retry, _ := row(); reason != "refused" || retry != 70 {
		t.Fatalf("after a retry: %q %d", reason, retry)
	}
	step(EventRemovedAtServer, Step{})
	if reason, _, retry, removed := row(); reason != "" || retry != 0 || removed != 10 {
		t.Fatalf("removed: %q %d %d", reason, retry, removed)
	}
}

// A link that was not made leaves a person who is listed, not hidden: the way out is Try again or Cancel.
func TestAPersonWhoseLinkFailedCanTryAgainOrBeCancelled(t *testing.T) {
	db := storetest.Open(t)
	id, _ := InvitePerson(db, "member", 1)
	if _, err := StepPerson(db, id, EventLinkFailed, Step{Reason: "x"}); err != nil {
		t.Fatal(err)
	}
	if err := BeginLink(db, id); err != nil {
		t.Fatal(err)
	}
	if s, _ := StateOf(db, id); s != StateMakingLink {
		t.Fatalf("after try again: %s", s)
	}
	if _, err := StepPerson(db, id, EventLinkMade, Step{Until: 9}); err != nil {
		t.Fatal(err)
	}
	if err := BeginLink(db, id); err != nil { // a link given again
		t.Fatal(err)
	}
	if _, err := StepPerson(db, id, EventAccepted, Step{}); err != nil {
		t.Fatal(err)
	}
	if err := BeginLink(db, id); !errors.Is(err, ErrNoInvite) {
		t.Fatalf("a link for a person who accepted: %v", err)
	}
}

// Nothing but this package writes a person's state: a statement elsewhere that sets one of its columns is another writer.
func TestOnlyThisPackageWritesAPersonsState(t *testing.T) {
	writes := regexp.MustCompile(`(?is)(UPDATE\s+people\s+SET|INSERT\s+(OR\s+\w+\s+)?INTO\s+people)[^"` + "`" + `]*\b(join_state|join_reason|retry_at|invite_expires_at|removed_at)\b`)
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, entry os.DirEntry, err error) error {
		if err != nil || entry.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		if rel, _ := filepath.Rel(filepath.Join(root, "data", "team"), path); !strings.HasPrefix(rel, "..") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if writes.Match(src) {
			t.Errorf("%s writes a column of a person's state", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
