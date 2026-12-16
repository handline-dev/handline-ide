package prompts

import (
	"context"
	"testing"
)

type captured struct {
	d        Decision
	answered bool
	err      error
}

func askCapture(t *testing.T, e *Env, c Capture) (<-chan captured, *Block) {
	t.Helper()
	out := make(chan captured, 1)
	go func() {
		d, ok, err := e.AskCapture(context.Background(), backendKey(e), "key of "+c.Bundle, c)
		out <- captured{d, ok, err}
	}()
	return out, waitOpen(t, e, "Capture "+c.Name)
}

func (c captured) failed() error { return c.err }

func decided(t *testing.T, ch <-chan captured) captured {
	t.Helper()
	return returned(t, ch)
}

func optionLabels(p map[string]any) (keys, labels []string) {
	opts, _ := p["options"].([]any)
	for _, o := range opts {
		m, _ := o.(map[string]any)
		keys, labels = append(keys, m["key"].(string)), append(labels, m["label"].(string))
	}
	return keys, labels
}

// A capture ask is a permission prompt that names the app and why, offers Allow once, Always allow the app for all agents and Don't
// allow, and is answered through the waiting call: a deny with its note, an allow, and an always that keeps the app before the call goes.
func TestACaptureAskIsAnsweredEachWay(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	kept := 0
	app := Capture{Bundle: "com.apple.Safari", Name: "Safari", Why: "see the login page", Keep: func() error { kept++; return nil }}

	call, b := askCapture(t, e, app)
	p := openPrompt(t, e, backendKey(e))
	keys, labels := optionLabels(p)
	if p["source"] != CaptureSource || p["reason"] != "see the login page" || p["app"].(map[string]any)["bundle"] != "com.apple.Safari" ||
		len(keys) != 3 || keys[0] != "allow" || keys[1] != AlwaysKey || keys[2] != "deny" ||
		labels[0] != "Allow once" || labels[1] != "Always allow Safari, for all agents" || labels[2] != "Don't allow" {
		t.Fatalf("%v", p)
	}
	if _, err := e.answer(asRon(), map[string]any{"agent": backendKey(e), "prompt": b.Fingerprint, "choice": "deny", "note": " not that one "}); err != nil {
		t.Fatal(err)
	}
	if c := decided(t, call); !c.answered || c.d.Allow || c.d.Note != "not that one" {
		t.Fatalf("%+v", c)
	}

	call, b = askCapture(t, e, app)
	if _, err := answers(e, b.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if c := decided(t, call); !c.d.Allow || kept != 0 {
		t.Fatalf("%+v, kept %d", c, kept)
	}

	call, b = askCapture(t, e, app)
	_ = refusal(t, mustErr(answers(e, b.Fingerprint, AlwaysKey)), "refused") // a member is not the owner
	if _, err := e.answer(asOwner(), map[string]any{"agent": backendKey(e), "prompt": b.Fingerprint, "choice": AlwaysKey}); err != nil {
		t.Fatal(err)
	}
	if c := decided(t, call); !c.d.Allow || kept != 1 {
		t.Fatalf("%+v, kept %d", c, kept)
	}
	if b, _ := e.get(b.ID); b.Label.String != "Allowed always" {
		t.Fatalf("label %q", b.Label.String)
	}
}

// An app with no bundle id cannot be kept, so Always allow is not offered and not taken.
func TestACaptureOfAnAppWithNoBundleOffersNoAlways(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	call, b := askCapture(t, e, Capture{Name: "tool", Why: "w"})
	if keys, _ := optionLabels(openPrompt(t, e, backendKey(e))); len(keys) != 2 || keys[0] != "allow" || keys[1] != "deny" {
		t.Fatalf("%v", keys)
	}
	_ = refusal(t, mustErr(e.answer(asOwner(), map[string]any{"agent": backendKey(e), "prompt": b.Fingerprint, "choice": AlwaysKey})), "bad_request")
	if _, err := answers(e, b.Fingerprint, "deny"); err != nil {
		t.Fatal(err)
	}
	decided(t, call)
}

// A daemon that stops while a capture ask waits leaves its row for the call that asks again with the same key, which takes it back.
func TestACaptureAskAskedAgainTakesItsRowBack(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	register(t, e)
	stopping := make(chan struct{})
	e.Stopping = stopping
	ctx, cancel := context.WithCancel(context.Background())
	first := make(chan captured, 1)
	app := Capture{Bundle: "com.apple.Notes", Name: "Notes", Why: "w", Keep: func() error { return nil }}
	go func() {
		d, ok, err := e.AskCapture(ctx, backendKey(e), "key of com.apple.Notes", app)
		first <- captured{d, ok, err}
	}()
	b := waitOpen(t, e, "Capture Notes")
	close(stopping)
	cancel()
	if c := decided(t, first); c.answered {
		t.Fatalf("%+v", c)
	}
	e.Stopping = nil
	call, again := askCapture(t, e, app)
	if again.ID != b.ID {
		t.Fatalf("a new row %d, not %d taken back", again.ID, b.ID)
	}
	if _, err := answers(e, again.Fingerprint, "allow"); err != nil {
		t.Fatal(err)
	}
	if c := decided(t, call); !c.d.Allow {
		t.Fatalf("%+v", c)
	}
}
