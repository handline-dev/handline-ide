package phone

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strconv"
	"time"

	"github.com/gorilla/websocket"

	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/protocol/rpc"
)

// answerWait bounds an answer given on a notice: iOS gives the app about 30 seconds in the background.
const answerWait = 20 * time.Second

// pushID is the id of Go's own device.push_token call on a link, whose answer does not go to JavaScript.
const pushID = "phone:push"

// SetPushToken keeps the push address iOS gave this phone (hex), sandbox for a development build, and gives it to the master of every
// joined cluster: the picked one's on its connection, at once when its hello was answered, else after it. sealPub is the phone's X-Wing
// public key (X25519 with ML-KEM-768, base64url) its notices are sealed for; "" for a phone that cannot make one (before iOS 26), whose
// notices stay sealed for its X25519 key.
func (c *Client) SetPushToken(token string, sandbox bool, sealPub string) {
	c.mu.Lock()
	c.push = &pushToken{Token: token, Sandbox: sandbox, SealPub: sealPub}
	var live []*link
	for _, l := range c.links {
		if l.ready.Load() {
			live = append(live, l)
		}
	}
	c.mu.Unlock()
	for _, l := range live {
		go l.givePush(c.pushParams())
	}
	list, err := c.joined()
	if err != nil {
		return
	}
	for _, k := range list {
		if k.Left || k.Picked {
			continue
		}
		go func(id string) {
			if err := c.session(id, leaveWait, func(call caller) error { return call("device.push_token", c.pushParams(), nil) }); err != nil {
				log.Print("phone: a cluster's main computer did not take the push address; the next start gives it again")
			}
		}(k.ID)
	}
}

type pushToken struct {
	Token   string
	Sandbox bool
	SealPub string
}

// pushParams is device.push_token's params, nil before iOS gave an address.
func (c *Client) pushParams() map[string]any {
	c.mu.Lock()
	p := c.push
	c.mu.Unlock()
	if p == nil {
		return nil
	}
	params := map[string]any{"platform": "apns", "token": p.Token, "sandbox": p.Sandbox, "request_id": fmt.Sprintf("push-%d", time.Now().UnixNano())}
	if p.SealPub != "" {
		params["seal_pub"] = p.SealPub
	}
	return params
}

// givePush gives l's master the push address, once its hello was answered.
func (l *link) givePush(params map[string]any) {
	if params == nil {
		return
	}
	if b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": pushID, "method": "device.push_token", "params": params}); err == nil {
		_ = l.send(b) // an ended connection gives it on the next
	}
}

// Answer gives the answer pressed on a notice of the cluster id: allow or deny an agent's permission prompt (kind prompt), approve or
// reject a proposal (kind proposal), item being the notice's id. An approval needs the subject from the notice. It has a connection
// of its own, so it works with the app in the background and another cluster picked.
func (c *Client) Answer(id, kind, item, subject string, allow bool) error {
	if kind == "proposal" && allow && subject == "" {
		return errors.New("the notice has no approval subject")
	}
	return c.session(id, answerWait, func(call caller) error {
		var view struct {
			Turn []requestRow `json:"turn"`
		}
		if err := call("requests.view", map[string]any{}, &view); err != nil {
			return err
		}
		row, ok := rowOf(view.Turn, kind, item)
		if !ok {
			return errGone
		}
		method, params, err := answerOf(row, subject, allow, func(agent string) ([]promptRead, error) {
			var got struct {
				Prompts []promptRead `json:"prompts"`
			}
			err := call("prompt.list", map[string]any{"agent": agent}, &got)
			return got.Prompts, err
		})
		if err != nil {
			return err
		}
		params["request_id"] = fmt.Sprintf("notice-%s-%s", kind, item)
		return call(method, params, nil)
	})
}

// errGone says the item was answered or ended before the answer reached it.
var errGone = errors.New("it is no longer waiting")

type requestRow struct {
	Source   string        `json:"source"`
	ID       string        `json:"id"`
	Agent    *string       `json:"agent"`
	Proposal *proposalRead `json:"proposal"`
}

type proposalRead struct {
	ID   int64  `json:"id"`
	Kind string `json:"kind"`
	// Sandbox is set on a sandbox ask, whose approve must name a grant.
	Sandbox *struct{} `json:"sandbox"`
}

type promptRead struct {
	ID      string         `json:"id"`
	Kind    string         `json:"kind"`
	Options []promptOption `json:"options"`
}

type promptOption struct {
	Key    string `json:"key"`
	Answer string `json:"answer"`
	Rule   string `json:"rule"`
}

func rowOf(rows []requestRow, kind, item string) (requestRow, bool) {
	for _, r := range rows {
		if r.Source == kind && r.ID == item {
			return r, true
		}
	}
	return requestRow{}, false
}

// answerOf is the call that answers row: a permission's plain Yes or its No, never the Yes that keeps a rule; a proposal's approve,
// with the subject from the notice, or reject.
func answerOf(row requestRow, subject string, allow bool, prompts func(agent string) ([]promptRead, error)) (string, map[string]any, error) {
	switch row.Source {
	case "proposal":
		if row.Proposal == nil {
			return "", nil, errGone
		}
		if row.Proposal.Kind == "preferences" {
			return "", nil, errors.New("open the proposal to review your preferences")
		}
		if !allow {
			return "proposal.decide", map[string]any{"proposal": row.Proposal.ID, "decision": "reject"}, nil
		}
		approve := map[string]any{"proposal": row.Proposal.ID, "decision": "approve", "subject": subject}
		if row.Proposal.Sandbox != nil {
			approve["grant"] = "once" // the narrow one; Always allow is chosen on the card
		}
		return "proposal.decide", approve, nil
	case "prompt":
		if row.Agent == nil {
			return "", nil, errGone
		}
		list, err := prompts(*row.Agent)
		if err != nil {
			return "", nil, err
		}
		want := "no"
		if allow {
			want = "yes"
		}
		for _, p := range list {
			if p.ID != row.ID {
				continue
			}
			if p.Kind != "permission" {
				return "", nil, errors.New("it asks more than allow or deny")
			}
			for _, o := range p.Options {
				if o.Answer == want && o.Rule == "" {
					return "prompt.answer", map[string]any{"agent": *row.Agent, "prompt": p.ID, "choice": o.Key}, nil
				}
			}
			return "", nil, errors.New("it has no such answer")
		}
		return "", nil, errGone
	}
	return "", nil, errors.New("it takes no answer from a notice")
}

// caller makes one call on a session and decodes its result into out, unless nil.
type caller func(method string, params map[string]any, out any) error

// session opens a connection of its own to the master of the cluster id, says hello, runs do on it and closes it, all within wait.
func (c *Client) session(id string, wait time.Duration, do func(caller) error) error {
	m, ok := joined.Of(id)
	if !ok {
		return errNotJoined
	}
	done, stop := make(chan error, 1), make(chan struct{})
	defer close(stop)
	go func() {
		ws, _, err := dial(id, m, directHead, c.change, stop)
		if err != nil {
			done <- errors.New("the computer does not answer")
			return
		}
		defer ws.Close()
		_ = ws.SetWriteDeadline(time.Now().Add(wait))
		_ = ws.SetReadDeadline(time.Now().Add(wait))
		n := 0
		call := func(method string, params map[string]any, out any) error {
			n++
			if err := ws.WriteJSON(map[string]any{"jsonrpc": "2.0", "id": n, "method": method, "params": params}); err != nil {
				return errors.New("the connection ended")
			}
			return readReply(ws, n, out)
		}
		if err := call("hello", map[string]any{"client": "phone", "protocol": rpc.Protocol, "token": m.Token}, nil); err != nil {
			done <- err
			return
		}
		done <- do(call)
	}()
	select {
	case err := <-done:
		return err
	case <-time.After(wait):
		return errors.New("the computer did not answer in time")
	}
}

// readReply reads ws up to the answer to the call n, its result decoded into out.
func readReply(ws *websocket.Conn, n int, out any) error {
	for {
		var r struct {
			ID     json.RawMessage `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  *struct {
				Message string `json:"message"`
			} `json:"error"`
		}
		if ws.ReadJSON(&r) != nil {
			return errors.New("the connection ended")
		}
		if string(r.ID) != strconv.Itoa(n) {
			continue
		}
		if r.Error != nil {
			return errors.New(r.Error.Message)
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(r.Result, out)
	}
}
