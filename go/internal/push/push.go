// Package push sends a notice to each paired phone that gave a push token (device.push_token), through the account server, which has
// the push key (docs/account-server.md, Notices). A notice is sealed for the phone's own key: the account server and Apple learn
// only that there is one.
package push

import (
	"errors"
	"sync"
	"time"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/protocol/devices"
)

// APNs is the one platform a notice is sent to.
const APNs = "apns"

// Note is one notification. Silent shows nothing: it moves the icon's number, and with Withdraw takes a notice down.
type Note struct {
	Title, Body string
	Data        map[string]string // what a tap opens, its kind and id, and ask, the Notice.kind it is
	ID          string            // the notice's id: a later note with the same id takes this one's place
	Withdraw    string            // the id of the notice a silent note takes down
	Badge       int
	KeepBadge   bool
	Silent      bool
	Quiet       bool         // shown with no sound
	Person      string       // whose devices it goes to: the person the item waits on; "" is every device
	Reply       bool         // of an agent's chat message, under the phone's own switch for those and not in the icon's number
	Batch       bool         // the one notice that stands for what a phone held: sent to the phone it is addressed to as it is
	At          int64        // when the item opened (unix seconds), which a phone's schedule holds it by; Put gives now when 0
	Delivery    *Delivery    // limits delivery and scopes a withdrawal to phones that received the notice
	Sent        func() error // called once n has gone to every phone it is for, or cannot; nil is nothing to do
}

// Delivery links a notice addressed to specific devices to its later withdrawal.
type Delivery struct {
	eligible  map[string]bool
	delivered sync.Map
}

// NewDelivery restricts a notice to deviceIDs and records successful sends for its withdrawal.
func NewDelivery(deviceIDs []string) *Delivery {
	delivery := &Delivery{eligible: make(map[string]bool, len(deviceIDs))}
	for _, id := range deviceIDs {
		delivery.eligible[id] = true
	}
	return delivery
}

func (n Note) targets(id string) bool {
	if n.Delivery == nil {
		return true
	}
	if n.Withdraw != "" {
		_, sent := n.Delivery.delivered.Load(id)
		return sent
	}
	return n.Delivery.eligible[id]
}

// Sender sends notes to the phones while this master is signed in at the account server.
type Sender struct {
	store   devices.Store
	account func() (accountsrv.Kept, bool)
	notes   chan Note
	retry   time.Duration // between tries while the account server does not answer
	now     func() time.Time
	Log     func(format string, args ...any)
	Owner   func() (string, error) // the install's owner, whose a device with no person is; nil is the first owner
	// Client is the client of server a push is sent with.
	Client func(server string) *accountsrv.Client
}

// queued is how many notes wait for Run before more are dropped.
const queued = 256

// New is a sender to store's phones as the owner machine account names; account is false while this master is not signed in as one.
func New(store devices.Store, account func() (accountsrv.Kept, bool)) *Sender {
	return &Sender{store: store, account: account, notes: make(chan Note, queued), retry: 15 * time.Second, now: time.Now, Client: accountsrv.New}
}

// Platforms is the platforms a notice can be sent to now: none while this master is not signed in.
func (s *Sender) Platforms() []string {
	if _, ok := s.account(); !ok {
		return []string{}
	}
	return []string{APNs}
}

// Put leaves n for Run. It never waits: with the queue full n is logged and dropped, so a slow account server does not hold the caller.
func (s *Sender) Put(n Note) {
	if n.At == 0 {
		n.At = s.now().Unix()
	}
	select {
	case s.notes <- n:
	default:
		s.log("push: the queue is full, a note was dropped")
	}
}

// Run sends each note left by Put, one at a time and in order, until stop.
func (s *Sender) Run(stop <-chan struct{}) {
	for {
		select {
		case <-stop:
			return
		case n := <-s.notes:
			if err := s.Notify(stop, n); err != nil {
				s.log("push: %v", err)
			}
		}
	}
}

// Notify sends n to every phone it is for, as that phone's switches have it. A token Apple says is no longer valid is dropped; another
// refusal is logged and the rest are still sent. While the account server does not answer n waits, as after a sleep the network is back
// later than the daemon; a stop then leaves it unsent. The error is the store's, or n.Sent's.
func (s *Sender) Notify(stop <-chan struct{}, n Note) error {
	ds, err := s.store.List()
	if err != nil {
		return err
	}
	owner := actor.OwnerKey
	if s.Owner != nil {
		if owner, err = s.Owner(); err != nil {
			return err
		}
	}
	account := sync.OnceValues(s.account)
	failed := false // a batch was not pushed to a phone it is for: what it holds is told again
	for _, d := range ds {
		if d.Push == nil || d.Push.SealPub == "" || n.Person != "" && personOf(d, owner) != n.Person {
			continue
		}
		if !n.targets(d.ID) {
			continue
		}
		toPhone, send := n.under(d.Notices)
		if !send {
			continue
		}
		k, ok := account()
		if !ok {
			failed = true
			break
		}
		p, err := toPhone.sealedFor(d)
		if err == nil {
			var stopped bool
			if stopped, err = s.push(stop, k, p, d.Name); stopped {
				return nil
			}
		}
		if err == nil && n.countGone() && d.Notices.Level != devices.LevelNothing {
			// Nothing waits any more: the batch notice of what the phone held goes too.
			if p, err = (Note{Silent: true, KeepBadge: true, Withdraw: devices.BatchID}).sealedFor(d); err == nil {
				_, err = s.push(stop, k, p, d.Name)
			}
		}
		failed = failed || err != nil
		switch {
		case accountsrv.Is(err, "gone"):
			if err := s.store.DropPush(d.ID, d.Push.Token); err != nil {
				return err
			}
			s.log("push: %s's token is no longer valid, dropped", d.Name)
		case err != nil:
			s.log("push: to %s: %v", d.Name, err)
		case n.Delivery != nil && n.Withdraw == "":
			n.Delivery.delivered.Store(d.ID, true)
		}
	}
	if n.Sent != nil && (!n.Batch || !failed) {
		return n.Sent()
	}
	return nil
}

// push sends p until the account server answers; stopped is true when stop came first.
func (s *Sender) push(stop <-chan struct{}, k accountsrv.Kept, p accountsrv.Push, phone string) (stopped bool, err error) {
	for told := false; ; told = true {
		select {
		case <-stop:
			return true, nil
		default:
		}
		err := s.Client(k.Server).Push(k.Key, p)
		var answer *accountsrv.Error
		if err == nil || errors.As(err, &answer) && answer.Code != "rate_limited" {
			return false, err
		}
		if !told {
			s.log("push: to %s: %v, trying again", phone, err)
		}
		select {
		case <-stop:
			return true, nil
		case <-time.After(s.retry):
		}
	}
}

// under is n as a phone's notice settings have it, and false when it is nothing to send. A silent note goes as it is. A shown one goes
// only when the phone's level lets its kind through and the phone does not hold it for a batch (its schedule, by when it opened); else
// the icon's number alone follows. An agent's chat message is under the phone's own switch for those, held the same way.
func (n Note) under(on devices.Notices) (Note, bool) {
	at := time.Unix(n.At, 0)
	switch {
	case n.Silent || n.Batch:
		return n, true
	case n.Reply:
		return n, on.Replies && !on.Held(at)
	case n.KeepBadge:
		return n, on.Level != devices.LevelNothing
	case !on.Allows(n.Data["ask"]) || on.Held(at):
		return Note{Badge: n.Badge, Silent: true}, true
	}
	return n, true
}

// countGone is whether n tells that nothing waits any more: a badge of 0.
func (n Note) countGone() bool { return n.Silent && n.Badge == 0 && !n.Reply && !n.KeepBadge }

// personOf is whose a device is: "" is owner's.
func personOf(d devices.Device, owner string) string {
	if d.Person == "" {
		return owner
	}
	return d.Person
}

func (s *Sender) log(format string, args ...any) {
	if s.Log != nil {
		s.Log(format, args...)
	}
}
