package termchan

import (
	"encoding/base64"
	"errors"
	"testing"

	"github.com/handline/handline/go/agentctl/term"
	"github.com/handline/handline/go/protocol/rpc"
)

// strayHost also lists %9, a pane no agent has.
type strayHost struct{ *fakeHost }

func (strayHost) ListTerminals() map[string]bool { return map[string]bool{"%1": true, "%9": true} }

type unlistedHost struct{ *fakeHost }

func (unlistedHost) ListTerminals() map[string]bool { return nil }

func TestAttachOnlyReportsAnUnownedTerminalMissingWhenItsHostAnswers(t *testing.T) {
	for _, test := range []struct {
		name       string
		handle     string
		localDown  bool
		runnerDown bool
	}{
		{name: "local host unanswered", handle: "%9", localDown: true},
		{name: "local host confirmed missing", handle: "%9"},
		{name: "runner offline", handle: "runner:%9", runnerDown: true},
		{name: "runner confirmed missing", handle: "runner:%9", localDown: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			r := holdRig(t)
			var local term.Backend = r.h
			if test.localDown {
				local = unlistedHost{r.h}
			}
			// A local lookup must not enumerate runners.
			r.e.Backend = func() term.Backend {
				return &term.Machines{Local: local, Remote: struct{ term.Remote }{}}
			}
			r.e.RunnerTerminals = func(node string) ([]string, error) {
				if test.handle != "runner:%9" || node != "runner" {
					t.Fatalf("asked the wrong runner: %s", node)
				}
				if test.runnerDown {
					return nil, errors.New("runner offline")
				}
				return []string{"%1"}, nil
			}
			_, err := r.e.attach(person("pat"), map[string]any{"terminal": test.handle})
			var failure *rpc.Error
			if !errors.As(err, &failure) {
				t.Fatalf("expected an RPC error, got %v", err)
			}
			if test.runnerDown || (test.localDown && test.handle == "%9") {
				if failure.Code != "refused" || failure.Data["gate"] != "state" || failure.Data["reason"] != "the terminal host could not be reached" {
					t.Fatalf("expected a host refusal, got %+v", failure)
				}
			} else if failure.Code != "not_found" || failure.Data["what"] != "terminal" || failure.Data["name"] != test.handle {
				t.Fatalf("expected a missing terminal, got %+v", failure)
			}
		})
	}
}

func TestAPaneNoAgentHasCanBeWatchedWhileTheHostListsItButTakesNoKeys(t *testing.T) {
	r := holdRig(t)
	r.e.Backend = func() term.Backend { return strayHost{r.h} }
	handle, agent, err := r.e.handleOf(map[string]any{"terminal": "%9"})
	if err != nil || handle != "%9" || agent != "" {
		t.Fatalf("a listed pane no agent has: %q %q %v", handle, agent, err)
	}
	if _, _, err := r.e.handleOf(map[string]any{"terminal": "%8"}); err == nil {
		t.Fatal("a pane the host does not list is not_found")
	}
	keys := map[string]any{"terminal": "%9", "data": base64.StdEncoding.EncodeToString([]byte("ls\r"))}
	if _, err := r.e.input(person("pat"), keys); gate(t, err) != "input_holder" {
		t.Fatalf("no agent, no holder: %v", err)
	}
	if len(r.h.sent) != 0 {
		t.Fatal("keys reached a pane no agent has")
	}
}
