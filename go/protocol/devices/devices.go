// Package devices is who may use the network listener: one-time pairing codes, device tokens kept as hashes,
// and the connections a device has open, which revoking it closes at once (contract/protocol.md, "Network").
package devices

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"net"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/owners"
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
	ID            string
	Name          string
	Created       int64
	LastSeen      *int64
	Address       string // the host it was paired on; "" for a device paired before addresses were kept
	Push          *Push  // nil until the device gives a push token
	Kind          string // what the client said it is at device.redeem (ios, android, web, desktop); "" when it did not say
	Client        string // the client its last hello named; "" before one
	Person        string // the person's key it belongs to: whose pairing code it redeemed; "" for the owner's
	Role          string // that person's role, owner or member; "" read as owner
	Node          string // a mac's or a server's node id, the machine it lends; "" for a phone or a browser
	Machine       string // the hardware fingerprint a joining machine named (sysres.MachineID); kept on its node, not listed
	EncPub        string // its public key (X25519, base64url), which its notices are sealed for; "" until it gave one
	AccountDevice string // the account-server registration to bind when pairing
	RecoverDevice string // an approved pairing with this id that has yet to say hello
	// TokenHash is the hash of its token as the store keeps it: what the device and this daemon share and the account server does not.
	TokenHash string
	Notices   Notices
}

// Notices is which notices a phone is sent and when, all its own: the level, a period it holds them for, quiet days and hours, in its own time
// zone (schedule.go), and whether an agent's chat message they have not read is told.
type Notices struct {
	Replies    bool
	Level      string   // LevelNeedsMe when unset
	Kinds      []string // the kinds of LevelCustom
	Every      int      // minutes a notice is held for a batch; 0 is right away
	QuietDays  []int    // weekdays, Sunday 0
	QuietHours QuietHours
	TZ         string // the phone's IANA zone
	ToldUntil  int64  // the time up to which the phone has been told (unix seconds)
}

// alreadyJoined refuses a join of a machine the master has already, by the name it gave itself, so whoever reads it knows which machine is meant.
func alreadyJoined(name string) error {
	if name == "" {
		return rpc.Refused(ErrAlreadyJoined.Error(), "already_joined", "")
	}
	return rpc.Refused(name+" has already joined", "already_joined", "")
}

// ErrNoPerson is a redeem of a code made for a person who has been removed since.
var ErrNoPerson = errors.New("the person this code was made for has been removed")

// ErrAlreadyJoined is a redeem with a node id this master already has as another person's.
var ErrAlreadyJoined = errors.New("the machine has already joined")

// ErrNameTaken is a rename to the name another device of the cluster has.
var ErrNameTaken = errors.New("another device has that name")

// Push is where a notification for a device goes: the token its OS gave.
type Push struct {
	Platform string // apns
	Token    string
	Sandbox  bool   // an APNs token of a development build, sent to the sandbox host
	SealPub  string // its hybrid post-quantum public key (X-Wing, base64url) that its notices are sealed for
}

// Store keeps the paired devices; a token is only ever given to it as a hash.
type Store interface {
	AddReplacing(d Device, tokenHash, replaces string) (replaced bool, err error)
	// Rejoin gives d.Person's machine with d.Node's id, else d.Machine's, tokenHash; found is false when there is none.
	// With an account registration it can rejoin only that registration's machine or the approved recovery device.
	Rejoin(d Device, tokenHash, self string) (got Device, found bool, err error) // never self, the master's own node
	ByTokenHash(hash string) (Device, bool, error)
	Delete(id string) (bool, error)
	RecordRemoval(id, hash, person, remover string, at int64) error
	Removal(hash string, after int64) (by string, at int64, err error)
	List() ([]Device, error)
	Touch(id string, ts int64) error
	SetClient(id, client string) error
	SetNode(id, person string, n NodeSet) (bool, error) // only while the device is still person's
	Rename(id, name string) (bool, error)               // ErrNameTaken when another device has name
	SetPush(id string, p Push) (bool, error)
	DropPush(id, token string) error // only while token is still the device's: a newer one it gave since stays
	SetEncPub(id, encPub string) error
	SetNotices(id string, n Notices) (bool, error) // not ToldUntil
	SetToldUntil(id string, until int64) error     // never back
}

type code struct {
	id      string // the pairing's id, which device.paired names so the screen that made the code sees who joined
	expires time.Time
	wrong   int
	host    string   // the host the pairing names, kept on the device it makes
	ips     []string // the IPs of the door it was made for, the only ones it redeems through; none redeems through any
	person  string   // who made it: the device it makes is theirs
	also    []string // the other hosts the pairing names as candidates, which keep their doors open as host does
}

// Door is one address a pairing can name: host:port, whether it is TLS and its certificate's fingerprint, whether the web page is
// served there, and the IPs its listeners bind.
type Door struct {
	Addr, Fingerprint string
	Signer            string // the fingerprint of the ML-DSA-65 key the door signs its connections with, beside the certificate's
	TLS, Web          bool
	IPs               []string
	// Also are the addresses of this machine's other doors a pairing names beside Addr (host:port each), served as Addr is: its link
	// carries them as candidates, and a code redeems through any of them.
	Also []string
}

// Manager is the pairing state of one daemon. Pairing codes live in memory only: a restart voids them.
type Manager struct {
	store Store
	kept  Kept // where an owner role is proved; nil proves only the first owner's
	now   func() time.Time

	mu         sync.Mutex
	codes      map[string]*code // by the hash of the code
	wrongs     map[string][]time.Time
	lockedTill map[string]time.Time
	conns      map[string]map[int]func() // by device id: what closes each open connection, by the order they logged in
	ports      map[string]map[int]func() // by device id: what closes each open /port connection, by the order they opened
	next       int
	maxConns   int
	// Log, when set, hears of each connection closed to make room: a client that leaks connections shows up by its device's name.
	Log func(format string, args ...any)
	// Update, when set, has the machine that joined as device id take the master's build (device.update); it refuses when it cannot.
	Update func(id string) error
	// UpdateCLI, when set, starts the update of vendor's CLI on the machine that joined as device d (device.update_cli) for person and
	// answers its action; CLIUpdate reads what the last one came to (device.cli_update). Both refuse when they cannot.
	UpdateCLI  func(d Device, vendor, person, requestID string) (map[string]any, error)
	InstallCLI func(d Device, vendor, person, requestID string) (map[string]any, error)
	CLIUpdate  func(d Device, vendor string) (map[string]any, error)
	// NodeDevice resolves a node ID to its paired device for CLI actions.
	NodeDevice func(node string) (string, error)
	// MakeMaster, when set, has the machine that joined as device id take the master's place (device.make_master); it refuses when it
	// cannot.
	MakeMaster func(id string, stopSharing bool) error
	// BeforeRevoke, when set, is told of a device about to be revoked, while its machine's node row is still there.
	BeforeRevoke func(id string)
	// Held, when set, is how many notices are kept for phone d's batch now.
	Held func(d Device) (int, error)
	// PushPlatforms is the platforms a notice can be sent to now; nil or none is push off.
	PushPlatforms func() []string
	// DefaultHost is the host a pairing names when it names none, Handline's pick. The daemon sets it.
	DefaultHost func() string
	// Candidates, when set, are the hosts this machine can be reached at now other than the one a pairing names: each that a door serves
	// is named in the pairing's link too, so a machine that joins finds this one whichever of its addresses answers. The daemon sets it.
	Candidates func() []string
	// DoorFor is the door that serves host, one of connection.addresses, opened for it when none is; ok is false when none can be. A
	// live code's host is in Hosts first, so the door it opens stays. The daemon sets it.
	DoorFor func(host string) (d Door, ok bool)
	// Changed, when set, is told that the hosts in demand may have changed: a code was used or a device revoked.
	Changed func()
	// Relay, when set, adds the relay to pairing and joining while this master is signed in at the account server.
	Relay *Relay
	// Self is the master's own node id: its own device (EnsureOwn) is listed as master and not revoked, as no one paired it.
	Self string
	// Renamed, when set, is told that a device's name changed: node.status names each machine by its device.
	Renamed func()
	// WorksFor, when set, is the person agent works for (its owner) and whether they are an owner; unset, an agent asks for no one.
	WorksFor func(agent string) (person string, owner bool, err error)
	// FirstOwner, when set, is the first owner's key ("" when it cannot be read), whose a device paired before people had keys is.
	FirstOwner func() string
	// PairBegan, when set, is told of each code device.pair made (its pairing id and when it expires); PairJoined of a device that joined
	// with it, PairFailed of how it ended before its code ran out otherwise (why, as a person reads it).
	PairBegan  func(pairing string, expires time.Time)
	PairJoined func(pairing string, said string)
	PairFailed func(pairing string, why string)
	// LastAction, when set, is the last action of a device's machine (an update or a make-main) as a list gives it; LastPairing the
	// last pairing's. nil gives none.
	LastAction  func(device string) map[string]any
	LastPairing func() map[string]any
	// LoginOwnerOf names the Handline account that owns a paired machine's AI logins.
	LoginOwnerOf func(node string) (key string, known bool)
	// Sharing, when set, is what a machine's row says of its Share: what was asked and answered of it (share_approval).
	Sharing func(node string) (map[string]any, error)
}

// MaxConnsPerDevice is how many connections one paired device may hold open at once. A client that leaks sockets fills the daemon's
// descriptors for everyone, so past this the oldest are closed to make room: the leaked ones are the old ones, and a client that is
// alive reconnects. Refusing the new one instead would lock the live app out until it was quit.
const MaxConnsPerDevice = 16

func New(store Store) *Manager {
	return &Manager{store: store, now: time.Now, codes: map[string]*code{}, wrongs: map[string][]time.Time{},
		lockedTill: map[string]time.Time{}, conns: map[string]map[int]func(){}, ports: map[string]map[int]func(){}, maxConns: MaxConnsPerDevice}
}

// NewProved is the manager of store's devices as their pairing records in kept prove them (Proved), with owner roles proved there too.
func NewProved(store Store, kept Kept) *Manager {
	m := New(Proved{Store: store, Kept: kept})
	m.kept = kept
	return m
}

// Owner is whether person's owner role is proved (owners.Proved).
func (m *Manager) Owner(person string) bool {
	if m.kept == nil {
		return person == actor.OwnerKey
	}
	return owners.Proved(m.kept, person)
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

// PairOn makes a one-time code for a device of person on the door of host ("" for Handline's pick), opening it when none is. ok is
// false, with no code made, when no door can serve host.
func (m *Manager) PairOn(ttl time.Duration, host, person string) (c string, expires time.Time, door Door, pairing string, ok bool) {
	if host == "" && m.DefaultHost != nil {
		host = m.DefaultHost()
	}
	if m.DoorFor == nil {
		c, expires, pairing = m.PairAt(ttl, Door{}, person)
		return c, expires, Door{}, pairing, true
	}
	// The code is kept before its door is opened, so the door is in demand from the start and no relisten closes it in between.
	c, expires, pairing = m.PairAt(ttl, Door{Addr: host}, person)
	var others []string
	if m.Candidates != nil {
		others = slices.DeleteFunc(m.Candidates(), func(h string) bool { return h == host })
		m.setAlso(c, others)
	}
	if door, ok = m.DoorFor(host); !ok {
		m.dropCode(c)
		return "", time.Time{}, Door{}, "", false
	}
	door.Also, door.IPs = m.otherDoors(door, others)
	m.mu.Lock()
	if live := m.codes[hashOf(c)]; live != nil {
		live.host, live.ips = hostOf(door.Addr), door.IPs
	}
	m.mu.Unlock()
	return c, expires, door, pairing, true
}

func (m *Manager) setAlso(c string, hosts []string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if live := m.codes[hashOf(c)]; live != nil {
		live.also = hosts
	}
}

// otherDoors is the addresses of the doors of hosts that are served as door is (the same certificate, or none like it), and door's IPs
// with theirs: a code made for door redeems through any of them. A host no door serves, or serves another way, is left out.
func (m *Manager) otherDoors(door Door, hosts []string) (also, ips []string) {
	ips = door.IPs
	for _, h := range hosts {
		other, ok := m.DoorFor(h)
		if !ok || other.TLS != door.TLS || other.Fingerprint != door.Fingerprint || other.Addr == door.Addr || slices.Contains(also, other.Addr) {
			continue
		}
		also = append(also, other.Addr)
		if len(door.IPs) > 0 {
			ips = append(slices.Clone(ips), other.IPs...)
		}
	}
	return also, ips
}

// PairAt makes a one-time code for a device of person, paired on door, and the pairing's id.
func (m *Manager) PairAt(ttl time.Duration, door Door, person string) (c string, expires time.Time, pairing string) {
	c, pairing = newCode(), "pair_"+random(6)
	m.mu.Lock()
	defer m.mu.Unlock()
	expires = m.now().Add(ttl)
	m.codes[hashOf(c)] = &code{id: pairing, expires: expires, host: hostOf(door.Addr), ips: door.IPs, person: person}
	return c, expires, pairing
}

// PairingOf is the id of the pairing the live code c belongs to, "" when it is no live code: a read, which counts for nothing.
func (m *Manager) PairingOf(c string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	if live, ok := m.codes[hashOf(strings.ToUpper(strings.TrimSpace(c)))]; ok && m.now().Before(live.expires) {
		return live.id
	}
	return ""
}

// GiveUp ends the pairing of live code c, for a device that said it could not use it: the code is dropped, so a new one is made. It
// is held to what redeeming c is: a host locked out, a code made for another door, a code that is none (a wrong try from remote) are all
// refused. It answers the pairing's id.
func (m *Manager) GiveUp(c, remote, door string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if until, locked := m.lockedTill[remote]; locked {
		if now.Before(until) {
			return "", rpc.Refused("too many wrong pairing codes from this address", "attempt_limit", "")
		}
		delete(m.lockedTill, remote)
	}
	h := hashOf(strings.ToUpper(strings.TrimSpace(c)))
	live, ok := m.codes[h]
	if ok && !now.Before(live.expires) {
		delete(m.codes, h)
		ok = false
	}
	if !ok || door != "" && len(live.ips) > 0 && !slices.Contains(live.ips, door) {
		m.wrongTry(remote, now)
		return "", pairingRefused()
	}
	delete(m.codes, h)
	return live.id, nil
}

func (m *Manager) dropCode(c string) {
	m.mu.Lock()
	delete(m.codes, hashOf(c))
	m.mu.Unlock()
}

// Hosts is the host of each live code, which keeps its door open.
func (m *Manager) Hosts() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	now, out := m.now(), []string{}
	for h, c := range m.codes {
		if !now.Before(c.expires) {
			delete(m.codes, h)
			continue
		}
		out = append(append(out, c.host), c.also...)
	}
	return out
}

func (m *Manager) changed() {
	if m.Changed != nil {
		m.Changed()
	}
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
			if door.Signer != "" {
				fp += "&sg=" + door.Signer
			}
		}
	}
	link := scheme + "://" + door.Addr + "/#pair=" + url.QueryEscape(code) + fp
	for _, also := range door.Also {
		link += "&a=" + url.QueryEscape(also)
	}
	return link
}

func hostOf(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

// NoLongerValid is why a code this daemon does not hold is refused: expired, used, wrong, or voided by a restart. A link is copied, not
// typed, so an old one is what it nearly always is.
const NoLongerValid = "This link is no longer valid: make a new one on the other Mac (Connect a device)"

func pairingRefused() *rpc.Error {
	return rpc.Refused(NoLongerValid, "pairing_code", "")
}

// Redeeming is one device.redeem: the code and what the client says it is, the caller's host, and the IP of the door it came through
// ("" on the local socket, where any code redeems). Replaces is the device id the client held for this daemon before.
type Redeeming struct {
	Code, Name, Kind, Node, Machine, Remote, Door, Replaces, EncPub string
	AccountDevice                                                   string
	RecoverDevice                                                   string
	// CloseOld, when set, is given what closes the old token's connections, to run once the new token is answered: a machine whose link
	// drops before it keeps the new token reads the refusal of the old one as having been removed. nil closes them at once.
	CloseOld func(closeAll func())
}

// RedeemReplacing is Redeem through a door, for a client that may have held r.Replaces for this daemon: when that is its person's device
// (no machine's), it is revoked in the same write that adds the new one, and its connections close (r.CloseOld); replaced says whether it
// went. A machine of the code's person that joins again (its node id, or its machine) keeps its device and node: the old token's
// connections close. pairing is the id device.pair gave the code.
func (m *Manager) RedeemReplacing(r Redeeming) (token string, d Device, pairing string, replaced bool, err error) {
	token, d, pairing, replaced, err = m.redeem(r)
	if err != nil {
		return token, d, pairing, replaced, err
	}
	m.changed()
	var gone []string
	if replaced {
		gone = append(gone, r.Replaces)
	}
	if d.Node != "" {
		gone = append(gone, d.ID) // a new device has none; a machine that joined again drops its old token's
	}
	closeAll := m.closerOf(gone)
	if r.CloseOld != nil {
		r.CloseOld(closeAll)
	} else {
		closeAll()
	}
	return token, d, pairing, replaced, nil
}

// JoinAs pairs a device of person with no code, for a device the account server says is theirs (person.join): as RedeemReplacing does
// with a code made for person through the relay door.
func (m *Manager) JoinAs(person string, r Redeeming) (token string, d Device, replaced bool, err error) {
	r.Code, _, _ = m.PairAt(time.Minute, Door{IPs: []string{rpc.RelayDoor}}, person)
	defer m.dropCode(r.Code)
	r.Door = rpc.RelayDoor
	token, d, _, replaced, err = m.RedeemReplacing(r)
	return token, d, replaced, err
}

// closerOf is what closes the connections devices ids have open now, and none they open later. Until it runs they are still the
// device's (Live): a connection taken out sooner would be answered unpaired on its next call.
func (m *Manager) closerOf(ids []string) func() {
	type open struct {
		of    map[string]map[int]func()
		id    string
		n     int
		close func()
	}
	var old []open
	m.mu.Lock()
	for _, of := range []map[string]map[int]func(){m.conns, m.ports} {
		for _, id := range ids {
			for n, f := range of[id] {
				old = append(old, open{of, id, n, f})
			}
		}
	}
	m.mu.Unlock()
	return func() {
		m.mu.Lock()
		for _, o := range old {
			delete(o.of[o.id], o.n)
			if len(o.of[o.id]) == 0 {
				delete(o.of, o.id)
			}
		}
		m.mu.Unlock()
		for _, o := range old {
			o.close()
		}
	}
}

func (m *Manager) redeem(r Redeeming) (token string, d Device, pairing string, replaced bool, err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := m.now()
	if until, locked := m.lockedTill[r.Remote]; locked {
		if now.Before(until) {
			return "", Device{}, "", false, rpc.Refused("too many wrong pairing codes from this address", "attempt_limit", "")
		}
		delete(m.lockedTill, r.Remote)
	}
	h := hashOf(strings.ToUpper(strings.TrimSpace(r.Code)))
	live, ok := m.codes[h]
	if ok && !now.Before(live.expires) {
		delete(m.codes, h)
		ok = false
	}
	// A code made for one door is wrong on any other: the same refusal, and it counts as a wrong try.
	if !ok || r.Door != "" && len(live.ips) > 0 && !slices.Contains(live.ips, r.Door) {
		m.wrongTry(r.Remote, now)
		return "", Device{}, "", false, pairingRefused()
	}
	token = "hld_" + random(32)
	d = Device{ID: "dev_" + random(6), Name: r.Name, Created: now.Unix(), Address: live.host, Kind: r.Kind, Person: live.person, Node: r.Node,
		Machine: r.Machine, EncPub: r.EncPub, AccountDevice: r.AccountDevice, RecoverDevice: r.RecoverDevice,
		Notices: Notices{Replies: true, Level: LevelNeedsMe, Kinds: slices.Clone(NoticeKinds), QuietHours: DefaultQuietHours}}
	if r.Node != "" && r.Node == m.Self {
		return "", Device{}, "", false, alreadyJoined(r.Name)
	}
	if r.RecoverDevice != "" && len(m.conns[r.RecoverDevice]) != 0 {
		return "", Device{}, "", false, alreadyJoined(r.Name)
	}
	if r.Node != "" && (r.AccountDevice == "" || r.RecoverDevice != "" || r.Replaces != "") {
		again, found, err := m.store.Rejoin(d, hashOf(token), m.Self)
		if errors.Is(err, ErrNoPerson) {
			delete(m.codes, h)
			return "", Device{}, "", false, pairingRefused()
		} else if errors.Is(err, ErrAlreadyJoined) {
			return "", Device{}, "", false, alreadyJoined(r.Name)
		} else if err != nil {
			return "", Device{}, "", false, err
		}
		if found {
			delete(m.codes, h)
			return token, again, live.id, false, nil
		}
	}
	if r.RecoverDevice != "" {
		return "", Device{}, "", false, alreadyJoined(r.Name)
	}
	if replaced, err = m.store.AddReplacing(d, hashOf(token), r.Replaces); errors.Is(err, ErrAlreadyJoined) {
		return "", Device{}, "", false, alreadyJoined(r.Name)
	} else if errors.Is(err, ErrNoPerson) {
		delete(m.codes, h)
		return "", Device{}, "", false, pairingRefused()
	} else if err != nil {
		return "", Device{}, "", false, err
	}
	delete(m.codes, h)
	return token, d, live.id, replaced, nil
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
	return m.revoke(id, "")
}

func (m *Manager) revoke(id, removedBy string) (bool, error) {
	if m.own(id) {
		return false, rpc.Refused("this is the main computer's own machine, which is not revoked", "device", "")
	}
	if m.BeforeRevoke != nil {
		m.BeforeRevoke(id)
	}
	m.mu.Lock()
	if removedBy != "" && m.kept != nil {
		if rec, ok := pairingOf(m.kept, id); ok && rec.Person != removedBy {
			// Save the facts before dropping the pairing proof.
			if err := m.store.RecordRemoval(id, rec.Hash, rec.Person, removedBy, m.now().Unix()); err != nil {
				m.mu.Unlock()
				return false, err
			}
		}
	}
	found, err := m.store.Delete(id)
	closers := m.openLocked(id)
	delete(m.conns, id)
	delete(m.ports, id)
	m.mu.Unlock()
	for _, f := range closers {
		f()
	}
	if found {
		m.changed()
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
			closers = append(closers, m.openLocked(d.ID)...)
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
	var errs []error
	for _, d := range ds {
		if d.Person != person {
			continue
		}
		if _, err := m.Revoke(d.ID); err != nil {
			errs = append(errs, err)
			if m.kept != nil { // a device that is not revoked still stops being theirs to log in with
				errs = append(errs, DropPairing(m.kept, d.ID))
			}
		}
	}
	return errors.Join(errs...)
}

// NodeSet is a change to a machine's node row: CPULimit its CPU limit in percent (nil keeps it, 0 is the default), CellularLimit its limit on cellular data (nil keeps it),
// Share whether it takes other people's work (nil keeps it, "" is its person's default), OwnTasks where it comes for its own person's
// tasks (nil keeps it, "" is the default).
type NodeSet struct {
	CPULimit      *int64
	CellularLimit *bool
	Share         *string
	OwnTasks      *string
}

// SetNode changes a machine's node row, the master's own included, for its own person and their agents only.
func (m *Manager) SetNode(id string, a Asker, n NodeSet) (Device, error) {
	ds, err := m.store.List()
	if err != nil {
		return Device{}, err
	}
	for _, d := range ds {
		if d.ID != id {
			continue
		}
		if d.Node == "" {
			return Device{}, rpc.Refused("only a Mac or a server of the team has these settings", "kind", "")
		}
		if !m.Allows(a, d, Switch) {
			return Device{}, rpc.Refused("only the person whose device it is sets it", "person", "")
		}
		if found, err := m.store.SetNode(id, d.Person, n); err != nil {
			return Device{}, err
		} else if !found {
			break // revoked or given to another person since
		}
		return d, nil
	}
	return Device{}, rpc.NotFoundError("no such device: " + id)
}

// SetMachine is SetNode of the device that lends machine node, with its device.changed event (actor is who asked) and, for a switch,
// Switched told.
func (m *Manager) SetMachine(node string, a Asker, n NodeSet, actor map[string]any, emit Emit) error {
	ds, err := m.store.List()
	if err != nil {
		return err
	}
	id := ""
	for _, d := range ds {
		if d.Node == node {
			id = d.ID
			break
		}
	}
	if id == "" {
		return rpc.NotFoundError("no device lends machine " + node)
	}
	d, err := m.SetNode(id, a, n)
	if err != nil {
		return err
	}
	var what []string
	if n.CPULimit != nil {
		what = append(what, "CPU limit changed")
	}
	if n.CellularLimit != nil {
		what = append(what, "limit on cellular data changed")
	}
	if n.Share != nil {
		what = append(what, "sharing changed")
	}
	if n.OwnTasks != nil {
		what = append(what, "where its person's tasks start changed")
	}
	if emit != nil {
		emit("device.changed", m.Row(d), actor, d.Name+" "+strings.Join(what, ", "))
	}
	return nil
}

// SetPush keeps the push token a device gave, in place of any it gave before. false when it is not paired.
func (m *Manager) SetPush(id string, p Push) (bool, error) { return m.store.SetPush(id, p) }

// NoticePatch is what a phone changes of its notices; nil is left as it is.
type NoticePatch struct {
	Replies    *bool
	Level      *string
	Kinds      *[]string
	Every      *int
	QuietDays  *[]int
	QuietHours *QuietHours
	TZ         *string
}

// SetNotices changes the phone's own notice settings. It is told as device.changed; the reply is the phone's row with how many notices it
// holds now (Held).
func (m *Manager) SetNotices(id string, p NoticePatch, actor map[string]any, emit Emit) (map[string]any, error) {
	d, found, err := m.device(id)
	if err != nil {
		return nil, err
	}
	if found {
		before := d.Notices
		n := &d.Notices
		if n.Level == "" {
			n.Level = LevelNeedsMe
		}
		if p.Replies != nil {
			n.Replies = *p.Replies
		}
		if p.Level != nil {
			n.Level = *p.Level
		}
		if p.Kinds != nil {
			n.Kinds = *p.Kinds
		}
		if p.Every != nil {
			n.Every = *p.Every
		}
		if p.QuietDays != nil {
			n.QuietDays = *p.QuietDays
		}
		if p.QuietHours != nil {
			n.QuietHours = *p.QuietHours
		}
		if p.TZ != nil {
			n.TZ = *p.TZ
		}
		found, err = m.store.SetNotices(d.ID, d.Notices)
		// What waited while the phone was told at once is not held for it now: its batch starts at this change.
		if err == nil && found && n.Holds() && (!before.Holds() || (before.Every == 0) != (n.Every == 0) || before.Level == LevelNothing) {
			err = m.store.SetToldUntil(d.ID, m.now().Unix())
			n.ToldUntil = max(n.ToldUntil, m.now().Unix())
		}
	}
	if err != nil {
		return nil, err
	}
	if !found {
		return nil, rpc.NotFoundError("no such device: " + id)
	}
	emit("device.changed", m.Row(d), actor, d.Name+"'s notices changed")
	return m.WithHeld(d, map[string]any{}), nil
}

// WithHeld adds to out the notices the phone holds now (held), which the database says, and returns it.
func (m *Manager) WithHeld(d Device, out map[string]any) map[string]any {
	out["held"] = 0
	if m.Held != nil && d.Notices.Holds() {
		if n, err := m.Held(d); err == nil {
			out["held"] = n
		}
	}
	return out
}

// List is the paired devices, each with whether it has a connection open; self, the caller's own device ("" for none), is current.
// person keeps only that person's devices; "" keeps all. Each row says the controls asker may use on it (may), unless asker is nil.
func (m *Manager) List(self, person string, asker *Asker) ([]map[string]any, error) {
	ds, err := m.store.List()
	if err != nil {
		return nil, err
	}
	var kept []Device
	for _, d := range ds {
		if person == "" || d.Person == person {
			kept = append(kept, d)
		}
	}
	m.mu.Lock()
	out := make([]map[string]any, 0, len(kept))
	for _, d := range kept {
		r := m.row(d)
		r["current"] = d.ID == self
		out = append(out, r)
	}
	m.mu.Unlock()
	for i, d := range kept {
		m.WithHeld(d, out[i]["notices"].(map[string]any))
		m.addSharing(d, out[i])
	}
	if m.LastAction != nil {
		for i, d := range kept {
			if last := m.LastAction(d.ID); last != nil {
				out[i]["last_action"] = last
			}
		}
	}
	for i, d := range kept {
		if asker != nil {
			out[i]["may"] = m.may(*asker, d)
		}
	}
	return out, nil
}

// Devices is every paired device as the store keeps it.
func (m *Manager) Devices() ([]Device, error) { return m.store.List() }

// PairedPerson returns the person of the device's current, proved pairing.
func (m *Manager) PairedPerson(device Device) (string, bool, error) {
	proved, ok, err := m.store.ByTokenHash(device.TokenHash)
	return proved.Person, ok && proved.ID == device.ID, err
}

// Row is a device as the Device schema shows it, for an event.
func (m *Manager) Row(d Device) map[string]any {
	m.mu.Lock()
	out := m.row(d)
	m.mu.Unlock()
	m.addSharing(d, out)
	return out
}

// addSharing adds to out what a machine's row says of its Share (Sharing); a read that fails adds nothing and is logged.
func (m *Manager) addSharing(d Device, out map[string]any) {
	if m.Sharing == nil || d.Node == "" {
		return
	}
	said, err := m.Sharing(d.Node)
	if err != nil {
		if m.Log != nil {
			m.Log("devices: whether %s is shared could not be read: %v", d.Name, err)
		}
		return
	}
	maps.Copy(out, said)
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
		"push": d.Push != nil, "kind": orNil(d.Kind), "client": orNil(d.Client), "current": false,
		"notices": m.noticesRow(d.Notices), "master": m.Self != "" && d.Node == m.Self}
}

// noticesRow is a phone's notice settings as devices.list shows them.
func (m *Manager) noticesRow(n Notices) map[string]any {
	if n.Level == "" {
		n.Level = LevelNeedsMe
	}
	next := any(nil)
	if now := m.now(); n.Holds() && n.Level != LevelNothing {
		next = n.ShownAt(now).Unix()
		if !n.Held(now) {
			next = nil
		}
	}
	return map[string]any{"replies": n.Replies, "level": n.Level, "kinds": nonNil(n.Kinds),
		"every": n.Every, "quiet_days": nonNil(n.QuietDays), "quiet_hours": map[string]any{"on": n.QuietHours.On, "from": n.QuietHours.From,
			"to": n.QuietHours.To}, "tz": n.TZ, "next_at": next}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// Know, Login, Live and Owner are rpc.NetGate.

func (m *Manager) Know(token string) (bool, error) {
	_, ok, err := m.store.ByTokenHash(hashOf(token))
	if err != nil {
		return false, err
	}
	return ok, nil
}

// RemovalRetention is how long a revoked token can receive the facts of its removal.
const RemovalRetention = 30 * 24 * time.Hour

// UnpairedToken adds removal details only for the token that was revoked.
func (m *Manager) UnpairedToken(token string) (*rpc.Error, error) {
	refusal := rpc.UnpairedError()
	if token == "" {
		return refusal, nil
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	by, at, err := m.store.Removal(hashOf(token), m.now().Add(-RemovalRetention).Unix())
	if err != nil {
		return nil, err
	}
	if at > 0 {
		refusal.Data["removed"] = true
		refusal.Data["by"] = by
		refusal.Data["at"] = at
	}
	return refusal, nil
}

// ByToken is the paired device token belongs to.
func (m *Manager) ByToken(token string) (Device, bool) {
	d, ok, err := m.store.ByTokenHash(hashOf(token))
	return d, ok && err == nil
}

// maxClient bounds the client a hello names that is kept on its device: it is a name/version, so this is room, not a format.
const maxClient = 200

func (m *Manager) Login(token, client string, closeConn func()) (id, name, person string, release func(), ok bool, err error) {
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
		return "", "", "", nil, false, err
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
	}, true, nil
}

// Port binds a connection of the door's /port to the paired device token belongs to: revoking the device calls closeConn, and release
// unbinds it. It is not one of the device's connections (Login): a page opens many, and none is a client of the daemon.
func (m *Manager) Port(token string, closeConn func()) (release func(), ok bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	d, found, err := m.store.ByTokenHash(hashOf(token))
	if !found || err != nil {
		return nil, false
	}
	m.next++
	n := m.next
	if m.ports[d.ID] == nil {
		m.ports[d.ID] = map[int]func(){}
	}
	m.ports[d.ID][n] = closeConn
	return func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		delete(m.ports[d.ID], n)
		if len(m.ports[d.ID]) == 0 {
			delete(m.ports, d.ID)
		}
	}, true
}

// openLocked is what closes each open connection of device id, its /port ones included. The caller holds m.mu.
func (m *Manager) openLocked(id string) []func() {
	var out []func()
	for _, f := range m.conns[id] {
		out = append(out, f)
	}
	for _, f := range m.ports[id] {
		out = append(out, f)
	}
	return out
}

func (m *Manager) Live(id string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.conns[id]) > 0
}

var _ rpc.NetGate = (*Manager)(nil)
