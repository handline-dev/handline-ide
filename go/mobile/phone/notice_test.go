package phone

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

const (
	sandbox = true
	allow   = true
	deny    = false
)

// pushOf is whether m lists the phone with a push address.
func (m *master) pushOf() bool {
	m.t.Helper()
	list, _ := m.ask("devices.list", map[string]any{})["devices"].([]any)
	for _, v := range list {
		if d, _ := v.(map[string]any); d["kind"] == "ios" {
			return d["push"] == true
		}
	}
	return false
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(hangWait); time.Now().Before(end); time.Sleep(50 * time.Millisecond) {
		if ok() {
			return
		}
	}
	t.Fatal("never came: " + what)
}

// The push address reaches the master of every joined cluster: the picked one's after the hello of its connection, another's on a
// connection of its own.
func TestThePushAddressReachesEveryJoinedCluster(t *testing.T) {
	a, b := startMaster(t), startMaster(t)
	c, n := newPhone()
	join(t, c, a)
	join(t, c, b) // picked
	c.SetPushToken("ab12", sandbox, "")
	waitFor(t, "the address at the cluster not shown", a.pushOf)
	if b.pushOf() {
		t.Fatal("the picked cluster got the address before its connection said hello")
	}
	hello(t, c, n)
	waitFor(t, "the address at the picked cluster", b.pushOf)
	select {
	case m := <-n.messages:
		t.Fatalf("Go's own answer reached JavaScript: %s", m)
	case <-time.After(300 * time.Millisecond):
	}
}

// A push address iOS gives after the picked cluster's hello was answered reaches its master on that connection.
func TestAPushAddressAfterTheHelloReachesThePickedCluster(t *testing.T) {
	m := startMaster(t)
	c, n := newPhone()
	join(t, c, m)
	hello(t, c, n)
	c.SetPushToken("ab12", sandbox, "")
	waitFor(t, "the address at the picked cluster", m.pushOf)
}

// An answer to an item that no longer waits says so, on a connection of its own to a cluster that is not picked.
func TestAnAnswerToWhatNoLongerWaitsSaysSo(t *testing.T) {
	a, b := startMaster(t), startMaster(t)
	c, _ := newPhone()
	first := join(t, c, a)
	join(t, c, b)
	if err := c.Answer(first, "proposal", "41", "seen-subject", allow); !errors.Is(err, errGone) {
		t.Fatalf("answer: %v", err)
	}
}

func TestApprovalWithoutANoticeSubjectDoesNotConnect(t *testing.T) {
	c, _ := newPhone()
	if err := c.Answer("unjoined", "proposal", "41", "", allow); err == nil || errors.Is(err, errNotJoined) {
		t.Fatalf("subject must be checked before opening a session: %v", err)
	}
}

func TestAnAnswerIsThePlainYesOrNo(t *testing.T) {
	agent := "a7"
	prompts := func(string) ([]promptRead, error) {
		p := promptRead{ID: "p1", Kind: "permission", Options: []promptOption{{"always", "yes", "Bash(ls)"}, {"allow", "yes", ""}, {"deny", "no", ""}}}
		q := promptRead{ID: "q1", Kind: "question"}
		return []promptRead{p, q}, nil
	}
	row := requestRow{Source: "prompt", ID: "p1", Agent: &agent}
	for yes, key := range map[bool]string{allow: "allow", deny: "deny"} {
		method, params, err := answerOf(row, "", yes, prompts)
		if want := map[string]any{"agent": agent, "prompt": "p1", "choice": key}; err != nil || method != "prompt.answer" || !reflect.DeepEqual(params, want) {
			t.Errorf("allow %v: %s %v %v", yes, method, params, err)
		}
	}
	if _, _, err := answerOf(requestRow{Source: "prompt", ID: "q1", Agent: &agent}, "", allow, prompts); err == nil {
		t.Error("a question took Allow")
	}
	if _, _, err := answerOf(requestRow{Source: "prompt", ID: "gone", Agent: &agent}, "", allow, prompts); !errors.Is(err, errGone) {
		t.Errorf("a prompt gone: %v", err)
	}
	if _, _, err := answerOf(requestRow{Source: "task", ID: "3"}, "", allow, prompts); err == nil {
		t.Error("a task took an answer from a notice")
	}
}

func TestAProposalAnswerUsesTheReadSubjectOnlyForApproval(t *testing.T) {
	row := requestRow{Source: "proposal", ID: "5", Proposal: &proposalRead{ID: 5}}
	method, params, err := answerOf(row, "notice-version", allow, nil)
	if want := map[string]any{"proposal": int64(5), "decision": "approve", "subject": "notice-version"}; err != nil || method != "proposal.decide" || !reflect.DeepEqual(params, want) {
		t.Errorf("approve: %s %v %v", method, params, err)
	}
	method, params, err = answerOf(row, "", deny, nil)
	if want := map[string]any{"proposal": int64(5), "decision": "reject"}; err != nil || method != "proposal.decide" || !reflect.DeepEqual(params, want) {
		t.Errorf("reject: %s %v %v", method, params, err)
	}
}

func TestPreferencesProposalTakesNoAnswerFromANotice(t *testing.T) {
	row := requestRow{Source: "proposal", ID: "5", Proposal: &proposalRead{ID: 5, Kind: "preferences"}}
	for decision, subject := range map[bool]string{allow: "notice-version", deny: ""} {
		if method, params, err := answerOf(row, subject, decision, nil); err == nil || method != "" || params != nil {
			t.Errorf("allow %v: %s %v %v", decision, method, params, err)
		}
	}
}

func TestAnswerOfSandboxAskNamesGrant(t *testing.T) {
	row := requestRow{Source: "proposal", ID: "9", Proposal: &proposalRead{ID: 9, Kind: "sandbox", Sandbox: &struct{}{}}}
	_, params, err := answerOf(row, "s", allow, nil)
	if err != nil || params["grant"] != "once" {
		t.Fatalf("params = %v, err = %v; want grant once", params, err)
	}
}

// The phone's hybrid seal key goes with its push address, and a phone with none sends no key.
func TestThePushAddressCarriesTheSealKeyWhenThePhoneHasOne(t *testing.T) {
	c, _ := newPhone()
	c.SetPushToken("ab12", sandbox, "")
	if _, ok := c.pushParams()["seal_pub"]; ok {
		t.Fatal("a phone with no seal key sent one")
	}
	c.SetPushToken("ab12", sandbox, "key-bytes")
	if got := c.pushParams()["seal_pub"]; got != "key-bytes" {
		t.Fatalf("seal_pub = %v", got)
	}
}
