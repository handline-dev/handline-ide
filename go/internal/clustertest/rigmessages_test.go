package clustertest

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type receivedMessage struct {
	Session string `json:"session"`
	Origin  string `json:"origin"`
	Launch  bool   `json:"launch"`
	Content string `json:"content"`
}

// countMarker checks a unique word the row itself put in one message, once in the continuing conversation and at most once in every other.
func countMarker(raw []byte, current, marker string) (string, bool) {
	if current == "" {
		return "the continuing conversation is unknown", false
	}
	counts := map[string]int{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		var message receivedMessage
		if err := json.Unmarshal(scanner.Bytes(), &message); err != nil {
			return "a received message could not be read: " + err.Error(), false
		}
		if strings.Contains(message.Content, marker) {
			if message.Session == "" {
				return "a received message has no conversation", false
			}
			counts[message.Session]++
		}
	}
	if err := scanner.Err(); err != nil {
		return err.Error(), false
	}
	if counts[current] != 1 {
		return fmt.Sprintf("the continuing conversation took the message %d times", counts[current]), false
	}
	others := 0
	for session, n := range counts {
		if n > 1 {
			return fmt.Sprintf("conversation %s took the message %d times", session, n), false
		}
		if session != current {
			others++
		}
	}
	if others > 0 {
		return "taken once; also taken by the session that closed", true
	}
	return "taken once by the continuing conversation", true
}

func (r *rig) marker(marker string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(r.root, "starts", "typist.received"))
	if err != nil {
		return err.Error(), false
	}
	starts, err := os.ReadFile(filepath.Join(r.root, "starts", "typist.conversations"))
	if err != nil {
		return err.Error(), false
	}
	ids := strings.Fields(string(starts))
	if len(ids) == 0 {
		return "the continuing conversation is unknown", false
	}
	return countMarker(raw, ids[len(ids)-1], marker)
}

func TestRigCountsMarkersPerConversation(t *testing.T) {
	for _, test := range []struct {
		name                  string
		messages              []receivedMessage
		marker, current, text string
		want                  bool
	}{
		{"once in the last", []receivedMessage{{Session: "new", Content: "one"}}, "one", "new", "taken once by the continuing conversation", true},
		{"twice in one", []receivedMessage{{Session: "new", Content: "one"}, {Session: "new", Content: "one"}}, "one", "new", "took the message 2 times", false},
		{"once in both", []receivedMessage{{Session: "old", Content: "one"}, {Session: "new", Content: "one"}}, "one", "new", "also taken by the session that closed", true},
		{"only in the closed", []receivedMessage{{Session: "old", Content: "one"}}, "one", "new", "took the message 0 times", false},
		{"first of two", []receivedMessage{{Session: "new", Launch: true, Content: "one\ntwo"}}, "one", "new", "taken once", true},
		{"second of two", []receivedMessage{{Session: "new", Launch: true, Content: "one\ntwo"}}, "two", "new", "taken once", true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var raw []byte
			for _, message := range test.messages {
				line, _ := json.Marshal(message)
				raw = append(raw, append(line, '\n')...)
			}
			said, got := countMarker(raw, test.current, test.marker)
			if got != test.want || !strings.Contains(said, test.text) {
				t.Fatalf("got %v %q", got, said)
			}
		})
	}
}
