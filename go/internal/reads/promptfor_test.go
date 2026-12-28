package reads

import (
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/handline/handline/go/data/stream"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/data/team/teamtest"
	"github.com/handline/handline/go/protocol/rpc"
)

// The owner and Kim, a member, read the same two prompts in every read and event that carries one: "always" is offered to the owner
// alone, since only an owner can answer it, and without it the other choice says Allow.
func TestAlwaysIsOfferedOnlyToAnOwner(t *testing.T) {
	t.Parallel()
	for name, detail := range map[string]string{
		"rule":  `{"source":"hook","tool":"Bash","command":"npm test","rule":"Bash(npm test)","offer_rule":true,"agent":"x"}`,
		"grant": `{"source":"hook","tool":"Read","grant":["/agents"]}`,
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			e := testEnv(t)
			addAgent(t, e, "bob", "")
			bob := teamtest.Key(t, e.Home, "bob")
			run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
			seat, err := team.SeatFor(e.DB, bob, "p2", 1)
			if err != nil {
				t.Fatal(err)
			}
			now := time.Now().Unix()
			run(t, e, "INSERT INTO p_7031.prompt_blocks(id, agent, kind, fingerprint, title, panel, detail, first_seen, last_seen, answerable) VALUES"+
				"(1, ?, 'permission', 'bobs', 't', '[]', ?, ?, ?, 1), (2, ?, 'permission', 'kims', 't', '[]', ?, ?, ?, 1)", bob, detail, now, now, seat, detail, now, now)
			s := rpc.NewServer(nil, "x", 0, "local", func(string, ...any) {})
			Register(s, *e)
			run(t, e, "INSERT INTO board_requests(id, ref, ts, requester, target, body, state, kind) VALUES(1, 'aaaaaaa1', ?, 'p1', ?, 'go', 'landed', 'say'), (2, 'aaaaaaa2', ?, 'p2', ?, 'go', 'landed', 'say')", now, bob, now, seat)
			for _, c := range []struct {
				who, role, agent string // agent: whose session the person's is, bob or Kim's seat of it
				block            int64  // the id of the prompt's block, and of a message in that chat
				want             []string
			}{{"p1", "owner", bob, 1, []string{"allow", "always", "deny"}}, {"p2", "member", seat, 2, []string{"allow", "deny"}}} {
				who, want := c.who, c.want
				item, _, _, err := e.PromptItem(c.block)
				if err != nil {
					t.Fatal(err)
				}
				detailed, err := e.AgentDetailExtra(c.agent, OriginRepo)
				if err != nil {
					t.Fatal(err)
				}
				check := func(from string, prompt map[string]any) {
					t.Helper()
					var keys []string
					options, _ := prompt["options"].([]any)
					for _, o := range options {
						keys = append(keys, optionKey(o))
					}
					if !slices.Equal(keys, want) {
						t.Errorf("%s offers %s %v, want %v", from, who, keys, want)
						return
					}
					if label := options[0].(map[string]any)["label"]; label == "Allow once" != (who == "p1" && name == "rule") {
						t.Errorf("%s: the first choice says %v to %s", from, label, who)
					}
				}
				for _, method := range []string{"agent.get", "prompt.list", "chat.page", "chat.locate", "requests.view"} {
					params := map[string]any{"agent": bob}
					switch method {
					case "chat.locate":
						params = map[string]any{"request": fmt.Sprintf("aaaaaaa%d", c.block)}
					case "requests.view":
						params = nil
					}
					got, err := s.Dispatch(rpc.Caller{Kind: "person", Key: who, Role: c.role}, "t", "", method, params)
					if err != nil {
						t.Fatalf("%s: %v", method, err)
					}
					check(method, promptIn(t, got))
				}
				for typ, data := range map[string]any{"agent.detail": detailed, "chat.line": map[string]any{"item": item}} {
					b, err := json.Marshal(data)
					if err != nil {
						t.Fatal(err)
					}
					ev := &stream.Event{Topic: map[string]string{"agent.detail": "agents", "chat.line": "chat"}[typ], Type: typ, Agent: &c.agent, Data: b}
					if mine := e.EventFor(who, ev); mine != nil {
						ev = mine
					}
					check("the event "+typ, promptIn(t, ev.Data))
				}
			}
		})
	}
}

// promptIn is the one prompt in an answer: its own, the first of its prompts, or its transcript's prompt item's.
func promptIn(t *testing.T, answer any) map[string]any {
	t.Helper()
	b, err := json.Marshal(answer)
	if err != nil {
		t.Fatal(err)
	}
	var got struct {
		Prompt  map[string]any
		Prompts []map[string]any
		Items   []struct{ Prompt map[string]any }
		Item    struct{ Prompt map[string]any } // a chat.line's
		// Transcript is chat.locate's items.
		Transcript []struct{ Prompt map[string]any }
		Turn       []struct{ Prompt map[string]any } // requests.view's rows
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	for _, it := range slices.Concat(got.Items, got.Transcript, got.Turn) {
		if it.Prompt != nil {
			return it.Prompt
		}
	}
	if got.Item.Prompt != nil {
		return got.Item.Prompt
	}
	if len(got.Prompts) > 0 {
		return got.Prompts[0]
	}
	if got.Prompt == nil {
		t.Fatal(fmt.Sprint("no prompt in ", string(b)))
	}
	return got.Prompt
}
