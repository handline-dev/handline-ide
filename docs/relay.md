# The relay

A device and its master reach each other through the relay when no direct path works. The relay passes the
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

## Frames

Binary messages carry the devices' traffic. A frame is one byte `n` (1 to 255), then `n` bytes of a device id
(UTF-8), then the payload, which the relay passes unread.

- Sent: the id is the device the frame goes to.
- Received: the id is the device the frame came from.
- An owner machine (`role` `owner`) may send to any device of its cluster; any other device (`device` or `guest`)
  to the owner machines only.

Text messages come from the relay only, as JSON; a device sends none.

| Message | When |
|---|---|
| `{"type": "peers", "peers": [{"device", "role"}]}` | first, on connecting: who is there that this device may reach |
| `{"type": "peer", "device", "role", "up": true\|false}` | a device it may reach connected or left |
| `{"type": "gone", "device"}` | a frame was sent to a device that is not there, or that it may not reach; the frame was dropped |
| `{"type": "slow", "device", "retry_ms"}` | a frame was dropped by the account's rate; send again after `retry_ms` |

## Rate and allowance

The relay counts the payload bytes of every frame it passes for the cluster owner's account and adds them to the
account's day in the account server's store, once 64 KiB or 10 seconds have built up and when a device leaves. The
count is kept in the relay's own storage every 8 KiB, so at most that much goes uncounted when an idle relay is
unloaded. Two limits, both settings of the relay:

- A cap in bytes a second per account, always on. A second's worth may pass at once, and one frame larger than that
  passes when the account owes nothing; after that the sender is answered `slow`.
- Past the token's monthly `allowance` (when not 0) the account is held to a lower rate, the slowed rate.
