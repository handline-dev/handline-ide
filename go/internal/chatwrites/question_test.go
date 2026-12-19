package chatwrites

import (
	"fmt"
	"testing"
)

type fakeAnswerer struct {
	prompt int64 // the open question's row, 0 for none a call waits on
	got    []string
}

func (f *fakeAnswerer) AnswerTyped(agent, text, by, who string) (int64, error) {
	if f.prompt == 0 {
		return 0, nil
	}
	f.got = append(f.got, agent+"|"+text+"|"+who)
	return f.prompt, nil
}

// A person's message to an agent that waits on a question answers it: kept as their line, landed and never delivered, naming the prompt.
// A reply under a message, and any message with no question waiting, goes as before.
func TestAPersonsMessageAnswersTheQuestionItsAgentWaitsOn(t *testing.T) {
	t.Parallel()
	r := newRig(t)
	f := &fakeAnswerer{prompt: 7}
	r.answers = f
	s := r.server("")
	res := r.result(r.one(s, "chat.send", `{"agent":"alice","body":" the other one ","request_id":"a1"}`))
	rid := int64(res["request"].(float64))
	if len(f.got) != 1 || f.got[0] != r.k("alice")+"|the other one|"+r.k("human") {
		t.Fatalf("%v", f.got)
	}
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'landed' AND answers_prompt = 7 AND delivered_at IS NULL "+
		"AND body = 'the other one' AND founder_auth = 1", rid) != 1 {
		t.Fatal("kept as the person's landed line that names the prompt, never delivered")
	}

	res = r.result(r.one(s, "chat.send", fmt.Sprintf(`{"agent":"alice","body":"see this","parent":%d,"request_id":"a3"}`, rid)))
	if len(f.got) != 1 || r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND answers_prompt IS NULL", int64(res["request"].(float64))) != 1 {
		t.Fatal("a message under another answers no question")
	}

	f.prompt = 0
	res = r.result(r.one(s, "chat.send", `{"agent":"alice","body":"hi","request_id":"a2"}`))
	if r.count("SELECT COUNT(*) FROM requests WHERE id = ? AND state = 'queued' AND answers_prompt IS NULL", int64(res["request"].(float64))) != 1 {
		t.Fatal("with no question waiting a message goes as before")
	}
}
