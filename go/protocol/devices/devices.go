// Package devices is who may use the network listener: one-time pairing codes, device tokens kept as hashes,
// and the connections a device has open, which revoking it closes at once (contract/protocol.md, "Network").
package devices

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/protocol/rpc"
)

const (
	DefaultTTL = 300 * time.Second
	MaxTTL     = 600 * time.Second
	// wrongPerCode is how many wrong tries a live code survives; wrongPerHost wrong tries within hostWindow lock a
	// host out of device.redeem for hostLock.
	wrongPerCode = 5
	wrongPerHost = 5
	hostWindow   = 10 * time.Minute
	hostLock     = 15 * time.Minute
	codeAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	// codeLen letters of codeAlphabet's 32 are 80 bits: a code survives wrongPerCode wrong tries in all, so a guess wins 5 in 2^80.
	codeLen = 16
)

// Device is a paired device as devices.list shows it.
type Device struct {
	ID       string
	Name     string
	Created  int64
	LastSeen *int64
	Address  string // the host it was paired on; "" for a device paired before addresses were kept
	Push     *Push  // nil until the device gives a push token
	Kind     string // what the client said it is at device.redeem (ios, android, web, desktop); "" when it did not say
	Client   string // the client its last hello named; "" before one
	Person   string // the person's key it belongs to: whose pairing code it redeemed; "" for the owner's
	Role     string // that person's role, owner or member; "" read as owner
	Node     string // a mac's or a server's node id, the machine it lends; "" for a phone or a browser
	Lending  string // the node's run, pause or off; "" with no node
}

// Lendings are the states a lent machine is in: run starts new work there, pause lets what runs finish, off is not lent.
var Lendings = map[string]bool{"run": true, "pause": true, "off": true}

// ErrNoPerson is a redeem of a code made for a person who has been removed since.
var ErrNoPerson = errors.New("the person this code was made for has been removed")

// ErrAlreadyJoined is a redeem with a node id this master already has.
var ErrAlreadyJoined = errors.New("this machine has already joined")

// Push is where a notification for a device goes: the token its OS gave, for APNs or FCM.
type Push struct {
	Platform string // apns or fcm
	Token    string
	Sandbox  bool // an APNs token of a development build, sent to the sandbox host
}

// Store keeps the paired devices; a token is only ever given to it as a hash.
type Store interface {
	Add(d Device, tokenHash string) error
	AddReplacing(d Device, tokenHash, replaces string) (replaced bool, err error)
	ByTokenHash(hash string) (Device, bool, error)
	Delete(id string) (bool, error)
	List() ([]Device, error)
	Touch(id string, ts int64) error
	SetClient(id, client string) error
	SetNode(id, person string, n NodeSet) (bool, error) // only while the device is still person's
	SetPush(id string, p Push) (bool, error)
	DropPush(id, token string) error // only while token is still the device's: a newer one it gave since stays
}

type code struct {
	expires time.Time
	wrong   int
	host    string // the host the pairing names, kept on the device it makes
	person  string // who made it: the device it makes is theirs
}

// Door is one address a pairing can name: host:port, whether it is TLS and its certificate's fingerprint, and whether the web page is
// served there.
type Door struct {
	Addr, Fingerprint string
	TLS, Web          bool
}

// Manager is the pairing state of one daemon. Pairing codes live in memory only: a restart voids them.
type Manager struct {
	store Store
	now   func() time.Time

	mu         sync.Mutex
	codes      map[string]*code // by the hash of the code
	wrongs     map[string][]time.Time
	lockedTill map[string]time.Time
	conns      map[string]map[int]func() // by device id: what closes each open connection, by the order they logged in
	next       int
	maxConns   int
	// Log, when set, hears of each connection closed to make room: a client that leaks connections shows up by its device's name.
	Log func(format string, args ...any)
	// Update, when set, has the machine that joined as device id take the master's build (device.update); it refuses when it cannot.
	Update func(id string) error
	// MakeMaster, when set, has the machine that joined as device id take the master's place (device.make_master); it refuses when it
	// cannot.
	MakeMaster func(id string) error
	// BeforeRevoke, when set, is told of a device about to be revoked, while its machine's node row is still there.
	BeforeRevoke func(id string)
	// PushPlatforms is the platforms the daemon has push credentials for; none is push off.
	PushPlatforms []string
	// Doors is the door a pairing names, Handline's pick; ok is false while no door is open. The daemon sets it.
	Doors func() (d Door, ok bool)
	// DoorFor is the door that serves host, one of connection.addresses; ok is false when no open door serves it. The daemon sets it.
	DoorFor func(host string) (d Door, ok bool)
	// Self is the master's own node id: its own device (EnsureOwn) is not listed, set or revoked, as no one paired it.
	Self string
}

// MaxConnsPerDevice is how many connections one paired device may hold open at once. A client that leaks sockets fills the daemon's
// descriptors for everyone, so past this the oldest are closed to make room: the leaked ones are the old ones, and a client that is
// alive reconnects. Refusing the new one instead would lock the live app out until it was quit.
const MaxConnsPerDevice = 16

func New(store Store) *Manager {
	return &Manager{store: store, now: time.Now, codes: map[string]*code{}, wrongs: map[string][]time.Time{},
		lockedTill: map[string]time.Time{}, conns: map[string]map[int]func(){}, maxConns: MaxConnsPerDevice}
}

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

func random(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

func newCode() string {
	b := make([]byte, codeLen)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	var sb strings.Builder
	for i, x := range b {
		if i > 0 && i%4 == 0 {
			sb.WriteByte('-')
		}
		sb.WriteByte(codeAlphabet[int(x)%len(codeAlphabet)])
	}
	return sb.String()
}

// Pair makes a one-time code that lives ttl, on the door device.pair picks (none before Doors is set), and its link.
func (m *Manager) Pair(ttl time.Duration) (c string, expires time.Time, link string) {
	var door Door
	if m.Doors != nil {
		door, _ = m.Doors()
	}
	c, expires = m.PairAt(ttl, door, "")
	return c, expires, WebLink(door, c)
}

// PairAt makes a one-time code for a device of person, paired on door.
func (m *Manager) PairAt(ttl time.Duration, door Door, person string) (c string, expires time.Time) {
	c = newCode()
	m.mu.Lock()
	defer m.mu.Unlock()
	expires = m.now().Add(ttl)
	m.codes[hashOf(c)] = &code{expires: expires, host: hostOf(door.Addr), person: person}
	return c, expires
}

// WebLink is the pairing link: the browser page at door opened with the code, which it trades for a device token. A self-made
// certificate's fingerprint rides after it, so a Mac given the link joins with the certificate pinned (the page reads only the code); a
// door on Tailscale's own certificate needs none. A Wi-Fi door serves no page: its link is for a Mac's app.
func WebLink(door Door, code string) string {
	scheme, fp := "http", ""
	if door.TLS {
		scheme = "https"
		if door.Fingerprint != "" {
			fp = "&fp=" + door.Fingerprint
		}
	}
	return scheme + "://" + door.Addr + "/#pair=" + url.QueryEscape(code) + fp
}

func hostOf(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

func pairingRefused() *rpc.Error {
	return rpc.Refused("that pairing code is not valid", "pairing_code", "")
}

// Redeem trades a code for a device token, once. kind is what the client says it is, "" for nothing; node is a mac's or a server's node
// id, whose node row the device makes on Off. remote is the caller's host: wrong tries are counted per host.
func (m *Manager) Redeem(c, name, kind, node, remote string) (token string, d Device, err error) {
	token, d, _, err = m.RedeemReplacing(c, name, kind, node, remote, "")
	return token, d, err
}

// RedeemReplacing is Redeem for a client that held replaces for this daemon: when that is its person's device (no machine's), it is
// revoked in the same write that adds the new one, and its connections close; replaced says whether it went.
func (m *Manager) RedeemReplacing(c, name, kind, node, remote, replaces string) (token string, d Device, replaced bool, err error) {
	token, d, replaced, err = m.redeem(c, name, kind, node, remote, replaces)
	if err != nil || !replaced {
		return token, d, replaced, err
	}
	m.mu.Lock()
	closers := m.conns[replaces]
	delete(m.conns, replaces)
	m.mu.Unlock()
	for _, f := range closers {
		f()
	}
	return token, d, true, nil
}

func (m *Manager) redeem(c, name, kind, node, remote, replaces string) (token string, d Device, replaced bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if until, locked := m.lockedTill[remote]; locked {
		if now.Before(until) {
			return "", Device{}, false, rpc.Refused("too many wrong pairing codes from this address", "attempt_limit", "")
		}
		delete(m.lockedTill, remote)
	}
	h := hashOf(strings.ToUpper(strings.TrimSpace(c)))
	live, ok := m.codes[h]
	if ok && !now.Before(live.expires) {
		delete(m.codes, h)
		ok = false
	}
	if !ok {
		m.wrongTry(remote, now)
		return "", Device{}, false, pairingRefused()
	}
	token = "hld_" + random(32)
	d = Device{ID: "dev_" + random(6), Name: name, Created: now.Unix(), Address: live.host, Kind: kind, Person: live.person, Node: node}
	if node != "" {
		d.Lending = "off"
	}
	if replaced, err = m.store.AddReplacing(d, hashOf(token), replaces); errors.Is(err, ErrAlreadyJoined) {
		return "", Device{}, false, rpc.Refused(err.Error(), "already_joined", "")
	} else if errors.Is(err, ErrNoPerson) {
		delete(m.codes, h)
		return "", Device{}, false, pairingRefused()
	} else if err != nil {
		return "", Device{}, false, err
	}
	delete(m.codes, h)
	return token, d, replaced, nil
}

// wrongTry counts a wrong code against every live code and the host. Called with m.mu held.
func (m *Manager) wrongTry(remote string, now time.Time) {
	for h, c := range m.codes {
		if c.wrong++; c.wrong >= wrongPerCode || !now.Before(c.expires) {
			delete(m.codes, h)
		}
	}
	for h, ts := range m.wrongs {
		if now.Sub(ts[len(ts)-1]) >= hostWindow {
			delete(m.wrongs, h) // a host that has been quiet a whole window starts over
		}
	}
	var recent []time.Time
	for _, t := range m.wrongs[remote] {
		if now.Sub(t) < hostWindow {
			recent = append(recent, t)
		}
	}
	recent = append(recent, now)
	m.wrongs[remote] = recent
	if len(recent) >= wrongPerHost {
		m.lockedTill[remote] = now.Add(hostLock)
		delete(m.wrongs, remote)
	}
}

// Revoke cancels a device and closes its connections. false when it is not paired.
func (m *Manager) Revoke(id string) (bool, error) {
	if m.own(id) {
		return false, rpc.Refused("this is the master's own machine, which is not revoked", "device", "")
	}
	if m.BeforeRevoke != nil {
		m.BeforeRevoke(id)
	}
	m.mu.Lock()
	found, err := m.store.Delete(id)
	var closers []func()
	for _, f := range m.conns[id] {
		closers = append(closers, f)
	}
	delete(m.conns, id)
	m.mu.Unlock()
	for _, f := range closers {
		f()
	}
	return found, err
}

// own is whether id is the master's own device.
func (m *Manager) own(id string) bool {
	if m.Self == "" {
		return false
	}
	ds, err := m.store.List()
	if err != nil {
		return false
	}
	for _, d := range ds {
		if d.ID == id {
			return d.Node == m.Self
		}
	}
	return false
}

// Owns is whether device id is person's.
func (m *Manager) Owns(id, person string) bool {
	ds, err := m.store.List()
	if err != nil || person == "" {
		return false
	}
	for _, d := range ds {
		if d.ID == id {
			return d.Person == person
		}
	}
	return false
}

// CloseAllOf closes every connection of person's devices, which keep their tokens.
func (m *Manager) CloseAllOf(person string) {
	ds, err := m.store.List()
	if err != nil {
		return
	}
	var closers []func()
	m.mu.Lock()
	for _, d := range ds {
		if d.Person == person {
			for _, f := range m.conns[d.ID] {
				closers = append(closers, f)
			}
		}
	}
	m.mu.Unlock()
	for _, f := range closers {
		f()
	}
}

// RevokeAllOf revokes every device of person, and the pairing codes made for them: each device's connections close and its machine
// leaves (its node row goes with it).
func (m *Manager) RevokeAllOf(person string) error {
	m.mu.Lock()
	for h, c := range m.codes {
		if c.person == person {
			delete(m.codes, h)
		}
	}
	m.mu.Unlock()
	ds, err := m.store.List()
	if err != nil {
		return err
	}
	for _, d := range ds {
		if d.Person == person {
			if _, err := m.Revoke(d.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// MemoryMaxGB is the largest memory cap device.set takes, in GB.
const MemoryMaxGB = 1 << 20

// NodeSet is a change to a lent machine's node row: Lending its run, pause or off ("" keeps it), MemoryMaxGB its cap on the agents'
// memory in GB (nil keeps it, 0 puts it back to the master's agents_memory_max_gb).
type NodeSet struct {
	Lending     string
	MemoryMaxGB *int64
}

// SetNode changes a lent machine's node row, for its own person only (person is the caller's key).
func (m *Manager) SetNode(id, person string, n NodeSet) (Device, error) {
	ds, err := m.store.List()
	if err != nil {
		return Device{}, err
	}
	for _, d := range ds {
		if d.ID != id {
			continue
		}
		if d.Node == "" || d.Node == m.Self {
			return Device{}, rpc.Refused("only a Mac or a server that joined has Run, Pause and Off", "kind", "")
		}
		if person == "" || person != d.Person {
			return Device{}, rpc.Refused("only the person whose device it is sets it", "person", "")
		}
		if found, err := m.store.SetNode(id, person, n); err != nil {
			return Device{}, err
		} else if !found {
			break // revoked or given to another person since
		}
		if n.Lending != "" {
			d.Lending = n.Lending
		}
		return d, nil
	}
	return Device{}, rpc.NotFoundError("no such device: " + id)
}

// SetPush keeps the push token a device gave, in place of any it gave before. false when it is not paired.
func (m *Manager) SetPush(id string, p Push) (bool, error) { return m.store.SetPush(id, p) }

// List is the paired devices, each with whether it has a connection open; self, the caller's own device ("" for none), is current.
// person keeps only that person's devices; "" keeps all.
func (m *Manager) List(self, person string) ([]map[string]any, error) {
	ds, err := m.store.List()
	if err != nil {
		return nil, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]map[string]any, 0, len(ds))
	for _, d := range ds {
		if person != "" && d.Person != person || m.Self != "" && d.Node == m.Self {
			continue
		}
		r := m.row(d)
		r["current"] = d.ID == self
		out = append(out, r)
	}
	return out, nil
}

// Devices is every paired device as the store keeps it.
func (m *Manager) Devices() ([]Device, error) { return m.store.List() }

// Row is a device as the Device schema shows it, for an event.
func (m *Manager) Row(d Device) map[string]any {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.row(d)
}

func (m *Manager) row(d Device) map[string]any {
	var seen any
	if d.LastSeen != nil {
		seen = time.Unix(*d.LastSeen, 0).UTC().Format("2006-01-02T15:04:05Z")
	}
	role := d.Role
	if role == "" {
		role = "owner"
	}
	return map[string]any{"id": d.ID, "name": d.Name, "role": role, "person": orNil(d.Person),
		"created": time.Unix(d.Created, 0).UTC().Format("2006-01-02T15:04:05Z"), "last_seen": seen, "connected": len(m.conns[d.ID]) > 0,
		"push": d.Push != nil, "kind": orNil(d.Kind), "client": orNil(d.Client), "current": false, "lending": orNil(d.Lending)}
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Know, Login and Live are rpc.NetGate.

func (m *Manager) Know(token string) bool {
	_, ok, err := m.store.ByTokenHash(hashOf(token))
	return ok && err == nil
}

// maxClient bounds the client a hello names that is kept on its device: it is a name/version, so this is room, not a format.
const maxClient = 200

func (m *Manager) Login(token, client string, closeConn func()) (id, name, person string, release func(), ok bool) {
	m.mu.Lock()
	var evict []func()
	defer func() {
		m.mu.Unlock()
		for _, f := range evict {
			f()
		}
	}()
	d, found, err := m.store.ByTokenHash(hashOf(token))
	if !found || err != nil {
		return "", "", "", nil, false
	}
	for len(m.conns[d.ID]) >= m.maxConns {
		oldest := -1
		for n := range m.conns[d.ID] {
			if oldest < 0 || n < oldest {
				oldest = n
			}
		}
		evict = append(evict, m.conns[d.ID][oldest])
		if m.Log != nil {
			m.Log("  device %s (%s): at %d connections, closing the oldest for a new one", d.Name, d.ID, m.maxConns)
		}
		delete(m.conns[d.ID], oldest)
	}
	m.next++
	n := m.next
	if m.conns[d.ID] == nil {
		m.conns[d.ID] = map[int]func(){}
	}
	if closeConn == nil {
		closeConn = func() {}
	}
	m.conns[d.ID][n] = closeConn
	m.store.Touch(d.ID, m.now().Unix())
	if client != "" && len(client) <= maxClient {
		m.store.SetClient(d.ID, client)
	}
	return d.ID, d.Name, d.Person, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.conns[d.ID], n)
		if len(m.conns[d.ID]) == 0 {
			delete(m.conns, d.ID)
		}
		m.store.Touch(d.ID, m.now().Unix())
	}, true
}

func (m *Manager) Live(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.conns[id]) > 0
}

var _ rpc.NetGate = (*Manager)(nil)
