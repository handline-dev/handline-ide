// Package phone is the iPhone app's Go part: it joins the phone to clusters as an ios device and carries the app's JSON-RPC messages to
// the master of the one it shows, at the master's direct door or over the relay. gomobile binds it as an iOS framework
// (apps/phone/README.md), so its exported names keep to the types gomobile knows.
//
// Every credential of a cluster (the device token, the phone's own key, its key at the account server) is an entry of the Keychain the
// native side hands to NewClient; none of them is in a file, a log line or a message to JavaScript.
package phone

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"slices"
	"sync"

	"github.com/handline/handline/go/internal/accountsrv"
	"github.com/handline/handline/go/internal/hlclient"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/protected"
)

// Keychain keeps the phone's entries, each under three plain names (protected.Keeper).
type Keychain interface {
	// Get is the entry, "" for none; an error when it cannot be read, as before the phone's first unlock.
	Get(root, space, name string) (string, error)
	Put(root, space, name, value string) error
	// Delete removes the entry; none is no error.
	Delete(root, space, name string) error
}

// Receiver is the native side, told what the connections bring.
type Receiver interface {
	Message(conn int64, data string)
	Closed(conn int64, why string)
	// Removed says the computer removed this phone from cluster, whose entries are gone.
	Removed(cluster, name string)
}

// Connection identifies a link and how it reached the master.
type Connection struct {
	Number int64
	Way    string
}

// Client is the clusters this phone joined and its connection to the one it shows.
type Client struct {
	keys Keychain
	recv Receiver

	listMu sync.Mutex // the list of clusters, from its read to its write

	mu      sync.Mutex
	next    int64
	links   map[int64]*link
	changed chan struct{} // closed at each network change, and made anew
	dialing chan struct{} // ends the Connect still dialling when closed; nil when none is
	back    string        // the cluster whose direct door just answered beside a relayed link: its next dial waits for that door
	push    *pushToken    // the push address iOS gave, nil before it did
	lan     LAN           // the native side's look on the network, nil where there is none

	entryMu sync.Mutex // a cluster's entries, kept from a master's answer or forgotten

	inviteMu sync.Mutex // an invite's join or decline, one at a time

	pageMu sync.Mutex
	pages  map[int]*PagePort
}

// NewClient is the phone's clusters as keys keeps them. It is made once, at the app's start.
func NewClient(keys Keychain, recv Receiver) *Client {
	protected.Keep(keys)
	return newClient(keys, recv)
}

func newClient(keys Keychain, recv Receiver) *Client {
	c := &Client{keys: keys, recv: recv, links: map[int64]*link{}, changed: make(chan struct{})}
	if list, err := c.list(); err == nil {
		for _, k := range list {
			if k.Left { // the app ended meanwhile
				go func() { _, _ = c.drop(k.ID) }()
			}
		}
	}
	return c
}

// The list of clusters is an entry of its own, beside each cluster's entries, whose home name is the cluster's id.
const listRoot, listSpace, listName = "phone", "phone", "clusters"

type cluster struct {
	ID     string `json:"id"`
	Name   string `json:"name"` // as its master last said it, "" before the first hello
	Picked bool   `json:"picked"`
	Left   bool   `json:"left,omitempty"` // not this phone's, being joined or left: the next start drops what entries it has
	// Invited is a cluster joined by an invite as its person, who leaves it with the phone: a cluster joined anew in its place is not.
	Invited bool `json:"invited,omitempty"`
}

func (c *Client) list() ([]cluster, error) {
	raw, err := c.keys.Get(listRoot, listSpace, listName)
	if err != nil || raw == "" {
		return []cluster{}, err
	}
	list := []cluster{}
	return list, json.Unmarshal([]byte(raw), &list)
}

// joined is the list without the clusters being left.
func (c *Client) joined() ([]cluster, error) {
	list, err := c.list()
	return slices.DeleteFunc(list, func(k cluster) bool { return k.Left }), err
}

// edit writes the list as change leaves it, with one cluster picked while there is one.
func (c *Client) edit(change func([]cluster) []cluster) error {
	c.listMu.Lock()
	defer c.listMu.Unlock()
	list, err := c.list()
	if err != nil {
		return err
	}
	list = change(list)
	if !slices.ContainsFunc(list, func(k cluster) bool { return k.Picked }) {
		if i := slices.IndexFunc(list, func(k cluster) bool { return !k.Left }); i >= 0 {
			list[i].Picked = true
		}
	}
	b, err := json.Marshal(list)
	if err != nil {
		return err
	}
	return c.keys.Put(listRoot, listSpace, listName, string(b))
}

func at(list []cluster, id string) int {
	return slices.IndexFunc(list, func(k cluster) bool { return k.ID == id && !k.Left })
}

func pick(list []cluster, id string) {
	for i := range list {
		list[i].Picked = list[i].ID == id
	}
}

// picked is the cluster the phone shows, "" when it joined none.
func (c *Client) picked() (string, error) {
	list, err := c.joined()
	if i := slices.IndexFunc(list, func(k cluster) bool { return k.Picked }); err == nil && i >= 0 {
		return list[i].ID, nil
	}
	return "", err
}

// signedInAt is the account servers this phone's clusters are signed in at: the ones a link may name beside Handline's own.
func (c *Client) signedInAt() []string {
	list, _ := c.joined()
	var at []string
	for _, k := range list {
		if kept, ok := accountsrv.Load(k.ID); ok {
			at = append(at, kept.Server)
		}
	}
	return at
}

// Clusters is the joined clusters as JSON: [{"id", "name", "picked"}], one of them picked. An error is a Keychain that cannot be read,
// which says nothing of what was joined.
func (c *Client) Clusters() (string, error) {
	list, err := c.joined()
	if err != nil {
		return "", err
	}
	b, err := json.Marshal(list)
	return string(b), err
}

// Join pairs this phone, named name, with the master the pairing link names, and picks that cluster: its id. A cluster joined before is
// joined anew in its place.
func (c *Client) Join(pairing, name string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	id := hex.EncodeToString(b)
	// Listed before its first entry, so a join the app's end cuts short is dropped at the next start.
	if err := c.edit(func(list []cluster) []cluster { return append(list, cluster{ID: id, Left: true}) }); err != nil {
		return "", err
	}
	m, err := onceAllowed(pairing, allowWait, allowEvery, func() (joined.Master, error) {
		return hlclient.Join(id, pairing, name, "ios", "", "", c.signedInAt()...)
	})
	if err != nil {
		return "", errors.Join(err, c.forgetListed(id))
	}
	if err := c.listJoined(id, m, byPairing); err != nil {
		return "", errors.Join(err, c.forget(id))
	}
	return id, nil
}

// How a cluster was joined, for listJoined.
const byInvite, byPairing = true, false

// listJoined lists the cluster id, which m is the master of, as joined (by an invite when invited) and picks it, in place of one joined
// before that is m's too.
func (c *Client) listJoined(id string, m joined.Master, invited bool) error {
	old := ""
	err := c.edit(func(list []cluster) []cluster {
		list = slices.DeleteFunc(list, func(k cluster) bool { return k.ID == id })
		now := cluster{ID: id, Invited: invited}
		if i := slices.IndexFunc(list, func(k cluster) bool { return !k.Left && sameCluster(k.ID, m) }); i >= 0 {
			old, now.Name = list[i].ID, list[i].Name
			list[i].Left, list[i].Invited = true, false
		}
		list = append(list, now)
		pick(list, id)
		return list
	})
	if err != nil {
		return err
	}
	c.closeLinks(func(l *link) bool { return l.cluster != id })
	if old != "" {
		go func() { _, _ = c.drop(old) }()
	}
	return nil
}

// sameCluster is whether the cluster kept as id is m's: the two share an owner machine's key, or the door.
func sameCluster(id string, m joined.Master) bool {
	was, ok := joined.Of(id)
	if !ok {
		return false
	}
	return slices.ContainsFunc(was.Keys, func(k string) bool { return slices.Contains(m.Keys, k) }) ||
		slices.ContainsFunc(m.Addrs, func(a string) bool { return slices.Contains(was.Addrs, a) }) && was.Fingerprint == m.Fingerprint
}

var errNotJoined = errors.New("this phone did not join that cluster")

// Pick shows the cluster id: the connection to the one shown before ends.
func (c *Client) Pick(id string) error {
	found := false
	err := c.edit(func(list []cluster) []cluster {
		if found = at(list, id) >= 0; found {
			pick(list, id)
		}
		return list
	})
	if err != nil {
		return err
	}
	if !found {
		return errNotJoined
	}
	c.closeLinks(func(l *link) bool { return l.cluster != id })
	return nil
}

// Leave drops the cluster id from this phone, and this phone's device at its master, or, joined by an invite, its person there and at
// the account server; it is false when the master was not reached, and still lists the phone. Another joined cluster is picked when id was.
func (c *Client) Leave(id string) (bool, error) {
	found := false
	err := c.edit(func(list []cluster) []cluster {
		if i := at(list, id); i >= 0 {
			found, list[i].Left, list[i].Picked = true, true, false
		}
		return list
	})
	if err != nil {
		return false, err
	}
	if !found {
		return false, errNotJoined
	}
	c.closeLinks(func(l *link) bool { return l.cluster == id })
	return c.drop(id)
}

// drop has the master of the cluster id, marked left, forget this phone, or the person of a cluster joined by an invite, whose membership
// at the account server it ends too, then forgets the cluster here.
func (c *Client) drop(id string) (told bool, err error) {
	invited := false
	if list, err := c.list(); err == nil {
		invited = slices.ContainsFunc(list, func(k cluster) bool { return k.ID == id && k.Invited })
	}
	if m, ok := joined.Of(id); ok {
		told = c.tellLeft(id, m, invited)
	}
	if invited {
		if _, err := hlclient.LeaveMembership(id, leaveWait); err != nil {
			log.Print("phone: the membership at the account server was not ended")
		}
	}
	return told, c.forgetListed(id)
}

func (c *Client) forgetListed(id string) error {
	if err := c.forget(id); err != nil {
		return err
	}
	return c.edit(func(list []cluster) []cluster {
		return slices.DeleteFunc(list, func(k cluster) bool { return k.ID == id })
	})
}

// forget drops every entry kept for the cluster id.
func (c *Client) forget(id string) error {
	hlclient.LetRelayGo(id)
	c.entryMu.Lock()
	defer c.entryMu.Unlock()
	return errors.Join(joined.Forget(id), joined.ForgetBoard(id), accountsrv.Forget(id), accountsrv.ForgetKey(id))
}

// removed drops the cluster id, whose master no longer knows this phone, and says so once.
func (c *Client) removed(id string) {
	name, was := "", false
	err := c.edit(func(list []cluster) []cluster {
		if i := at(list, id); i >= 0 {
			name, was = list[i].Name, true
			list[i].Left, list[i].Picked = true, false
		}
		return list
	})
	if err != nil || !was {
		return
	}
	if err := c.forgetListed(id); err != nil {
		log.Print("phone: the entries of a cluster that removed this phone did not all go; the next start tries again")
	}
	c.recv.Removed(id, name)
}

// named keeps the name the cluster's master says it has.
func (c *Client) named(id, name string) {
	list, err := c.joined()
	if i := at(list, id); err != nil || name == "" || i < 0 || list[i].Name == name {
		return
	}
	if err := c.edit(func(list []cluster) []cluster {
		if i := at(list, id); i >= 0 {
			list[i].Name = name
		}
		return list
	}); err != nil {
		log.Print("phone: a cluster's name was not kept")
	}
}
