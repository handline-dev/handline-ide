# The relay

A device and its main computer reach each other through the relay when no direct path works. The relay passes the
devices' own encrypted messages between the devices of one cluster and keeps nothing of them; it reads only a
frame's header. The wire below is the same on any host: moving the relay changes only its address for the daemon
and the app.

- The relay answers at `wss://<account server host>/v1/relay`.
- Each device opens one WebSocket: `GET /v1/relay?token=<relay token>` with `Upgrade: websocket`. The token is
  the one the account server sells (see [account-server.md](account-server.md#relay-tokens)); the relay checks it
  with the account server's public key alone. A request without the upgrade gets `426 {"error": "upgrade_required"}`,
  a bad or expired token `401 {"error": "unauthorized"}`.
- The token's `cluster` decides which devices meet; its `device` names this connection. A second connection with
  the same `device` replaces the first, which is closed with code `4000`. A phone or a machine that changes network
  simply connects again.
- The connection lasts while its token does: the first frame after the token's `exp` closes it with code `4001`,
  and the device connects again with a new token. A cluster the account server does not know gets `401`.
- When the account server removes a device (or a person, which ends their devices), the relay closes that device's
  connection at once with code `4003` and answers a connect with its id `403 {"error": "removed"}` until the longest token it could
  hold has ended (24 h). The other devices are not touched. A new allowance reaches the open connections the same way.

## Frames

Binary messages carry the devices' traffic. A frame is one byte `n` (1 to 255), then `n` bytes of a device id
(UTF-8), then the payload, which the relay passes unread.

- Sent: the id is the device the frame goes to.
- Received: the id is the device the frame came from.
- An owner machine (`role` `owner`) may send to any device of its cluster; any other device (`device` or `guest`)
  to the owner machines only.
- A frame's payload is at most 69,632 bytes. The devices' largest transport message is 65,548 bytes (the phone too: its link is the same Go code), so they never reach it.

Text messages come from the relay only, as JSON; a device sends none.

| Message | When |
|---|---|
| `{"type": "peers", "peers": [{"device", "role"}]}` | first, on connecting: who is there that this device may reach |
| `{"type": "peer", "device", "role", "up": true\|false}` | a device it may reach connected or left |
| `{"type": "gone", "device"}` | a frame was sent to a device that is not there, or that it may not reach; the frame was dropped |
| `{"type": "slow", "device", "retry_ms"}` | a frame was dropped by the account's rate; send again after `retry_ms` |
| `{"type": "too_large", "device", "max_bytes"}` | a frame's payload was over `max_bytes` (69,632); the frame was dropped and nothing of it counted |

## Rate and allowance

The relay counts the payload bytes of every frame it passes for the cluster owner's account and adds them to the
account's day in the account server's store, once 64 KiB or 10 seconds have built up and when a device leaves. The
count is kept in the relay's own storage every 8 KiB, so at most that much goes uncounted when an idle relay is
unloaded. Two limits, both settings of the relay:

- A cap in bytes a second per account, always on. A second's worth may pass at once, and one frame larger than that
  passes when the account owes nothing; after that the sender is answered `slow`.
- Past the token's monthly `allowance` (when not 0) the account is held to a lower rate, the slowed rate.

## Between devices

Inside a frame's payload, two devices talk end to end; the relay cannot read it. A dialing device (a joined machine, the
app, a phone) opens a session with its main computer, and streams inside the session, each carrying what a TCP connection to the
main computer's door would (HTTP, `/rpc` as a WebSocket). The Go side is `go/internal/relay`.

- **Keys:** every machine and app has a static X25519 key, kept in the protected store's `relay-keys` folder, which no
  agent session reads, and a machine also an ML-KEM-768 key (a 64-byte seed beside it); the iPhone app keeps its X25519 key per cluster in the Keychain. The X25519 public key is `enc_pub` at the account server. The pairing link's `nk` is the main
  computer's *master key*: its X25519 public key, then the SHA-256 of its ML-KEM encapsulation key (64 bytes, base64url), so the QR stays small.
  A joined device is given its main computer's master key and the plain X25519 key (32 bytes) of every owner machine the main
  computer paired (never one the account server lists that it did not pair), so it reaches a main computer that moved with no new pairing.
- **Session:** Noise `Noise_IKpsk2_25519_ChaChaPoly_SHA256`, prologue the ASCII bytes `handline relay v2`. The dialer is
  the initiator and knows the main computer's static key; only the device holding that key can answer, so the dialer needs to
  know no relay device id: it sends a hello sealed to each key it trusts to every `owner` peer on the relay. The main computer
  takes any dialer; what it may do is its device token's to say inside the session. The PSK is the shared secret of an ML-KEM-768
  encapsulation to the main computer's ML-KEM key, so a session is closed to anyone who breaks only X25519 (or only ML-KEM). The dialer
  asks for the key first (`5`, answered by `6` with the 1,184-byte key), and refuses one whose SHA-256 differs from the fingerprint in
  its master key; a plain 32-byte key takes the key as given, which still shields a recording of the session. There is no
  session without it: a hello of the version before (`1`) is answered `7`, "update Handline".
- **Payload:** one byte of type, the session id (4 bytes, big endian, the dialer's pick), then: `4` the dialer's Noise message,
  whose payload is the 1,088-byte ML-KEM ciphertext, `2` the main computer's answer (a Noise message), `3` a transport message,
  `5` a request for the ML-KEM key, `6` the key, `7` a refusal as too old, `1` the retired hello. A new hello from a device replaces its
  session.
- **A transport message** carries its Noise nonce in the clear (8 bytes, big endian) before the ciphertext, so a dropped
  frame does not stop the ones after it; a nonce below one already taken is a replay and is dropped.
- **Inside a transport message:** the stream id (4 bytes, big endian; the dialer's, odd from 1), one byte of op, the
  stream's frame number from this side (4 bytes, big endian, the open's 0), and for op `2` the stream's bytes, at most
  65,510 a message: `1` open, `2` data, `3` close (both ways), `4` sync. There is no flow control: a reader that falls
  16 MiB behind ends its stream.
- **A lost frame:** `slow` ends only the streams that missed a frame. A stream whose next frame number skips one ends
  at both ends. After `retry_ms` the sender sends a sync on stream 0: the highest stream the other side opened that it
  saw (4 bytes), then for each stream it holds its id and how many frames it sent (4 bytes each). The
  receiver ends a stream whose count differs, or that the sender no longer holds though it saw it (a dropped close),
  and closes at the sender one it does not hold. A side sends its opens in the order of their ids. `gone`, the peer leaving or the link ending ends the session and its
  streams; the dialer opens a new one.
- **The app on a joined Mac:** a device has one place on the relay, and the Mac's runner holds it, so the app goes through the
  runner: while a home is a runner its daemon listens on `127.0.0.1` at the port of its `-listen` and passes each
  connection, byte for byte, to a new stream to the main computer. It takes one only while the runner's own link is over the
  relay or a direct path (below), and closes it at once otherwise.
- **The relay is the last resort:** a runner tries the main computer's doors (same network or Tailscale), then a direct path
  (below), then the relay. For 10 seconds after a direct link ends only the doors are dialed, and a runner linked over the relay
  asks the doors and tries a direct path every minute: once either answers, the relayed link ends, with the app's streams, and
  both go direct.
- **Text only:** on a relayed stream the main computer answers the board, chat, terminal, files and diffs, and a Ready's
  pictures; live screens and agent web pages answer `same network only`.

## The direct path

Two Macs on different networks without Tailscale try a direct UDP path before the relay. The Go side is `go/internal/holepunch`,
on pion/ice and quic-go.

- **Finding it:** each side gathers its addresses with ICE: its own interfaces' (a VPN's left out) and the outside address public
  STUN servers (Cloudflare's, Google's) see. No TURN: with no path, the link stays on the relay.
- **Offers:** the runner opens `/direct` on the main computer's relay door with its device token (`Authorization: Bearer`), inside
  the session above, and sends its offer as JSON: ICE's credentials, its addresses, and the SHA-256 of a certificate it made for this
  one path. The main computer answers its own. A device that is not a machine of the cluster is refused.
- **Streams:** QUIC over the path ICE found, the runner the client. Each end accepts only the certificate whose hash the other's offer
  named, so the path is as trusted as the relay session the offers crossed. Each QUIC stream carries what a TCP connection to the
  main computer's door would.
- **Counts as direct:** a connection on the path is marked `direct`, not `relay`: the board's copy, live screens and agent web pages
  work as on the same network, and once the link is on the path the runner leaves the relay.
- **What each side learns:** each side learns the other's public address, and the STUN servers see both.
