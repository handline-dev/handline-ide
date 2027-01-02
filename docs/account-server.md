# The account server

The account server knows accounts, their teams, devices and plans, sells relay tokens, and passes a phone's notices
to Apple. Nothing of the work passes it in the clear: devices talk end to end through the relay, and a notice is sealed
for its phone. It runs as a Cloudflare Worker with D1 from the private
server repository; the daemon, the app and the relay are built against this page.

- Production: `https://api.handline.dev`. Staging is a separate worker with its own database; its address is kept in the server repository.
- API requests and answers are JSON unless a call specifies a browser form or redirect. An API error is a 4xx with `{"error": "<code>"}`.
- A device call carries `Authorization: Bearer <device key>`; a missing or removed key gets `401 unauthorized`.
- Times are unix seconds.

For AI logins on a Mac with several team engines, the main computer tells each runner the ownership key of its own
Handline account. The key is a SHA-256 digest of the lower-cased sign-in email. The runner keeps the key locally for its
next start, when it compares it with the Mac's own account key. This comparison uses the digest alone and stores no AI
login on the account server.

## What it stores

- Accounts: the email, and for each provider (`google` or `github`) its id for the person. The name is kept empty
  and the provider's tokens are dropped.
- Teams and the account that owns each.
- Devices: id, team, kind (`desktop` or `phone`), whether it is an owner machine, created, last seen, a SHA-256
  of its device key, its public encryption key (X25519, 32 bytes, base64url), and the invited person it is bound to
  (empty for the owner's devices).
- Account keys: a SHA-256 hash and the account it signs in, until the key is revoked or the account is deleted.
- Memberships: a person of a team other than its owner, by the team's own key for that person (the daemon's
  person id, at most 64 of `A-Z a-z 0-9 _ -`) and the account that signed in with their invite. An account may own
  one team and be a member of others; a team has each person and each account once.
- Join tickets: a hash, the team, 15 minutes.
- Person invites: a hash, the team, the person key, and an expiry (the server's `INVITE_SECONDS`, 7 days).
  An accepted invite also keeps the account that accepted it until the invite ends. The daily cron deletes expired invites.
- Plans: state, renewal date and the Stripe subscription behind it. Nothing else of a payment.
- Relayed bytes per account per day.
- Device days (`device_days`): account, team, device, device kind, day, connects, seconds connected, relayed payload
  bytes, and country (the edge's `request.cf.country`). One row per device per day; no content. Kept `USE_KEEP_DAYS` days
  (365), a var of the account Worker.
- IPs seen (`ip_seen`): account, device or the sign-in, IP (`CF-Connecting-IP`), kind (`relay` or `signin`), day. One row
  per device, IP and day. Kept `IP_KEEP_DAYS` days (30), a var of the account Worker.
- An account's `suspended_at`, set and cleared by the owner of the server by hand.
- Sign-ins in flight: a browser's session (60 minutes, with no IP or browser string; the sign-in's IP goes to `ip_seen`), a hashed one-time code
  (3 minutes), a device code (15 minutes).

A daily cron run of the account Worker deletes device days and IPs past their periods; both go with the account
(`ON DELETE CASCADE`). No person, device or team names, no IP beyond `ip_seen`, no work, no code, no model account, and nothing of a notice: not the
phone's push address, nor what was sent or when.

## Sign-in

Google or GitHub only; no passwords. Sign-in runs on better-auth; the providers call back to
`https://<host>/auth/callback/{google|github}`. An account needs a verified email. A token call without
`app` or `invite` signs the main computer in as an owner machine or adds a phone as a device. This call creates
the account's own team if it does not yet exist.

### Accept a person invite in the browser

The invite page at `https://handline.dev/join/<ticket>` accepts the invite before any app opens.
The inviter's and team's names ride in the original link's fragment. The page keeps them in session storage
across the provider redirect.

- `GET /v1/browser` with browser credentials answers `{"email","provider"}` for a live browser session, or
  `204` without one. Only the Handline site's origin may read it with credentials. An existing session can join
  directly. Otherwise the page offers Google and GitHub.
- `POST /v1/join` is a form with `ticket` and optional `provider` (`google` or `github`). The server checks
  the Handline site's `Origin` before acting. With the provider omitted it uses the browser session. For provider
  sign-in, a short-lived HttpOnly cookie carries the ticket to the callback.
- One atomic write creates the membership and marks the invite used by the account, without creating a device.
  A refusal leaves the invite unchanged. While the invite is live, the same account can accept it again
  successfully. An account that owns the team or is in it as another person cannot accept it.
- The browser returns to `https://handline.dev/join/<ticket>#joined=<cluster id>&email=<email>&provider=<provider>`
  or `https://handline.dev/join/<ticket>#failed=<code>`. Both fragments include `as=<account server origin>` so
  the page can retry against the same server. Fragment values are URL-encoded. The failure codes are
  `invite_used`, `invite_ended`, `already_member`, `cancelled`, `signin_failed`, and `suspended`.
- The page opens the Mac app with `handline://team/<cluster id>#name=<team name>`. The app uses its Handline
  account and the team id from the link. On a phone, the invite can still go to the phone app for redemption.

### Sign in to the Mac app

1. The app opens `GET /v1/signin?redirect_uri=<loopback>&state=<state>&code_challenge=<challenge>&code_challenge_method=S256&device=<display name>`
   with the same loopback and PKCE validation described below. The browser offers both providers, or Continue to
   the app when there is a live browser session. Confirming takes the browser back to the listener with the
   one-time code and the original state.
2. `POST /v1/signin/token` with `{"code","code_verifier","app":true}` answers
   `{"account":{"id","email","provider"},"account_key":"hla_…","clusters":[{"id","owner","person"}]}`.
   `person` is null for the account's own team. The app keeps the account key in its protected store. This
   sign-in does not make any devices or teams. An unusable code or verifier answers `400 invalid_grant`.
3. With `Authorization: Bearer <account key>`, `GET /v1/account` answers the account and teams.
   `DELETE /v1/account/key` revokes that key and answers `204`. A missing or revoked key answers
   `401 unauthorized`. Memberships are listed newest first. App sign-in and account-key calls for a suspended
   account answer `403 suspended`, except `DELETE /v1/account/key`, which still revokes the presented key
   without returning account data.
4. The app opens the team named by the link. Without a link, it uses the newest membership, then its own
   team if there are no memberships. If the account has no matching team, the app shows “No team on this account.” `POST /v1/clusters/<id>/devices` with the account key and `{"kind","enc_pub"}`
   returns the device grant below. The account must belong to the team. A member's grant binds the device
   to their person key. An owner signing in this way receives `owner:false, person:null` and an existing owner
   machine approves the new device separately. A person's first device can continue at once. A later device waits
   for approval by one of that person's existing devices. An inaccessible team answers `404 not_found` and an
   invalid body answers `400 invalid_request`. Repeating the same registration with the same account key, team,
   and `enc_pub` recovers the same device id and key while that device exists. The app keeps `enc_pub` across retries.

### Sign in with an invite on a phone or an older app

A sign-in that carries `"invite"` in the token call joins the invited team: the account becomes the person's
membership, its device is bound to that person, and no team of the account's own is made. The same atomic
write creates the device and records the successful use. The sign-in code is still spent if the call fails.
An unknown, expired or used invite answers `400 invalid_invite`. The phone's QR pairing flow uses its existing tickets. An account that owns the team
or is in it as another person, or a person already bound to another account, gets `409 already_member`.

### A desktop with a browser (loopback, RFC 8252)

1. The app listens on `http://127.0.0.1:<port>/<path>`, makes a PKCE verifier (RFC 7636, 43 to 128 characters) and opens the
   browser at `GET /v1/signin/{google|github}?redirect_uri=<that address>&state=<random, at most 128 characters>&code_challenge=<base64url SHA-256 of the verifier>&code_challenge_method=S256`.
   Only `http://127.0.0.1` or `http://[::1]` is taken as `redirect_uri`, and only `S256` as the method.
2. After the provider, the page names the account and asks "Sign in Handline on this computer?"; its Sign in button
   sends the browser to the listener with `?code=<code>&state=<state>`. A sign-in that did not finish comes back as
   `?error=access_denied&state=<state>`. The code works once, for 3 minutes.
3. `POST /v1/signin/token` `{"code", "code_verifier", "device": {"kind", "enc_pub"}, "invite"?}` answers the grant below. A
   missing or wrong verifier answers `400 invalid_grant` and spends the code.
4. The listener holds the browser until the code is redeemed, then sends it on to `GET /v1/signin/done` (Signed in) or, when
   the sign-in did not finish or the redeem failed, `GET /v1/signin/failed`, whose Open Handline is `handline://open`.
   On the phone the sign-in sheet closes as soon as the code arrives, so its listener sends the browser on at once.

### A machine without a browser (device code)

1. `POST /v1/signin/device` `{"kind": "desktop"|"phone"}` answers
   `{"device_code", "user_code": "FECQUKDE", "verification_uri", "verification_uri_complete", "expires_in": 900, "interval": 5}`.
2. The machine shows `user_code` and `verification_uri` (`https://<host>/device`); the person opens it on any
   screen, signs in, sees the code, the account and what is asking (Owner machine or Phone), and presses Sign in. Each step is a form posted from that page
   alone, so a link on another site cannot sign a stranger's machine in to the account of whoever clicks it.
3. The machine polls `POST /v1/signin/token` `{"device_code", "device": {"kind", "enc_pub"}, "invite"?}` every `interval`
   seconds: `400 {"error": "authorization_pending"}` until the person has approved (`slow_down` when it polls
   faster, `access_denied` when the person pressed Cancel, `expired_token` after 15 minutes), then the grant. The
   `kind` must be the one the code was asked for, else `invalid_grant` and the code is spent.

### The grant

```json
{
  "account": { "id": "…", "email": "…", "provider": "google" },
  "cluster": "…",
  "device": { "id": "…", "key": "hld_…", "owner": true, "person": null }
}
```

When the provider is known, `account.provider` is `google` or `github`.
`person` is the person key of an invited sign-in's device, else `null`.

The device key is shown once and kept in the protected store. A used, expired or unknown code is
`400 invalid_grant`.

### What a device keeps of its sign-in

A home keeps two sign-ins in the protected store: its grant, and the Mac app's account key. Both follow one table
(`go/internal/accountsrv/standing.go`), and each record holds where it stands, so a restart goes on from there.

```mermaid
stateDiagram-v2
  [*] --> SignedOut
  SignedOut --> Waiting: Device code started
  SignedOut --> SignedIn: Code redeemed
  Waiting --> SignedIn: Approved or code redeemed
  Waiting --> SignedOut: Cancelled, denied, 15 minutes or sign out
  SignedIn --> Ended: The server no longer takes the key
  SignedIn --> Suspended: The account is suspended
  Suspended --> SignedIn: The server takes the key again
  Suspended --> Ended: The key is gone
  Ended --> WaitingAgain: Device code started
  Ended --> SignedIn: Code redeemed
  WaitingAgain --> SignedIn: Approved or code redeemed
  WaitingAgain --> Ended: Cancelled, denied or 15 minutes
  SignedIn --> SigningOut: Sign out
  Ended --> SigningOut: Sign out
  WaitingAgain --> SigningOut: Sign out
  Suspended --> SigningOut: Sign out
  SigningOut --> SignedOut: Gone at the server
```

`signin.status` and `hl device app-account` answer `refused` for `Ended` and `Suspended` with that as the `reason`,
and `waiting` for `Waiting` and `WaitingAgain`. Only the grant waits on a device code. A suspended account, and a
sign-out still owed, refuse a new sign-in. A sign-out stops using the key at once and asks the server until the
registration is gone. A refusal counts only as the server's own error code, and a late answer about an old key or
device code changes nothing. A place a joined team gives replaces the grant in any of these but `SigningOut`, and
is dropped when the home leaves that team.

## Devices and tickets

| Call | Who | Body | Answer |
|---|---|---|---|
| `GET /v1/me` | any device | | `{"cluster", "device": {"id", "kind", "owner", "person"}}` |
| `GET /v1/devices` | any device | | `{"devices": [{"id", "kind", "owner", "person", "created_at", "last_seen_at", "enc_pub"}]}` |
| `POST /v1/devices` | owner | `{"kind", "owner", "enc_pub"}` | `201 {"id", "key"}` |
| `DELETE /v1/devices/{id}` | owner; any device for its own id, also while suspended | | `204`; `404 not_found` outside the team; a device's own key answers `401 unauthorized` once it is gone |
| `POST /v1/tickets` | owner | | `201 {"ticket", "expires_at"}`, 15 minutes |
| `POST /v1/tickets/redeem` | anyone with the ticket | `{"ticket"}` | `{"cluster", "token", "expires_at"}`; once, else `400 invalid_ticket` |
| `POST /v1/invites` | owner | `{"person"}` | `201 {"ticket", "expires_at"}` |
| `GET /v1/members` | owner | | `{"members": [{"person", "created_at", "email", "provider"}], "seats"}` |
| `DELETE /v1/members/{person}` | owner | | `204`, and the person's devices and open invites in the team end; `404 not_found` when it has none |
| `DELETE /v1/membership` | a member's device | | `204`: the person leaves, and their devices, this one too, and open invites in the team end; `403 forbidden` from an owner machine |

A member's `provider` is `google` or `github` when recorded by the accepting sign-in. For older memberships
where the accepting provider could not be recovered, it is null.

A call an owner machine alone may make gets `403 forbidden` from another device.

`seats` is the number of members, the owner not counted: the quantity a team pays for. A person invite link
carries its ticket, and the inviter's and the team's names ride only in the link's `#` fragment for the link page to
show; the server never sees them.

Joining a machine elsewhere: the main computer's join link carries a ticket. The joining machine redeems it for a guest
relay token, reaches the main computer through the relay, and the main computer registers it with `POST /v1/devices` and hands it
the key over their encrypted channel. `GET /v1/devices` is how a phone that signed in learns the owner machines'
public keys.

## Relay tokens

`POST /v1/relay-token` with a device key answers `{"token", "expires_at"}`, good for 24 hours, and marks the device
seen. `GET /v1/relay-key` answers `{"alg": "Ed25519", "public_key": "<32 bytes, base64url>"}`.

A token is three dot-separated parts: `v1.<payload>.<signature>`.

- `payload`: base64url, no padding, of the UTF-8 JSON
  `{"cluster": string, "device": string, "role": "owner"|"device"|"guest", "account"?: string, "kind"?: "desktop"|"phone", "allowance": integer, "exp": integer}`.
  `role` is `owner` for an owner machine, `device` for any other device, `guest` for a redeemed ticket (its
  `device` is `guest-<random>`). Tokens issued to devices include `account`, the device's account ID (which may
  belong to a team member), and `kind`, the device's kind. Guest tokens omit both fields. `allowance` is the
  relayed bytes a month the team owner's account may use, 0 for no limit. `exp` is unix seconds.
- `signature`: base64url, no padding, of the Ed25519 signature over the ASCII bytes of `v1.<payload>`.

A relay checks the signature with the public key alone and refuses a token whose `exp` has passed, so a relay on
any host checks the same token unchanged. A removed device's last token works until it expires, 24 hours at most.

## Allowance

`GET /v1/usage` with a device key answers `{"month": "YYYY-MM", "bytes", "allowance", "over"}` for the team
owner's account: `over` is true once this month's relayed bytes pass a non-zero allowance. The relay adds each account's bytes per
day to the account server's store. The allowance without a
plan and with an active one are settings of the server, 0 (no limit) until set.

## Payment

Stripe sells the plan as the merchant (Managed Payments): its Checkout takes the payment and files the sales tax,
and its customer portal cancels, changes the card and gives receipts.

| Call | Who | Answer |
|---|---|---|
| `POST /v1/checkout` | owner | `{"url"}` of Stripe's Checkout for the team owner's account; `409 already_subscribed` with an active plan |
| `POST /v1/billing-portal` | owner | `{"url"}` of Stripe's customer portal; `404 no_plan` before any purchase |

The app opens the url in the browser; Stripe sends the person back to a page of the server that says to go back to
Handline. A server without Stripe keys answers both with `503 not_configured`.

Stripe calls `POST /stripe/webhook`, signed. A subscription's event sets the account's plan from the subscription
as Stripe has it then: active while it is active, trialing or past due (Stripe retrying the card), with the end of its
period as the renewal date; a plan a newer subscription keeps active is not ended by an older one ending. A completed
checkout whose billing country is not the United States is cancelled at once and refunded.

The plan sets the allowance a relay token carries (see Allowance).

## Notices

A phone's notice goes from its main computer to the account server, which alone holds the push key, and on to Apple. Only
iPhones get notices.

`POST /v1/push` with an owner machine's device key sends one:

| Field | |
|---|---|
| `token` | the phone's push address, as Apple gave it (hex) |
| `sandbox` | `true` for an address of a development build |
| `silent` | `true` shows nothing: it moves the icon's number, wakes the app with `sealed`, or both |
| `badge`? | the icon's number; without it the number stays as it is |
| `sealed`? | what the notice says, for the phone alone (below), at most 3,500 characters; a push that shows something has it |
| `collapse`? | 1 to 64 of `A-Z a-z 0-9 _ -`: a later push with the same one takes this one's place on the phone |

It answers `204` once Apple has taken it. Refusals:

| Answer | When |
|---|---|
| `400 invalid_request` | a field is missing or wrong, or a silent push has neither `badge` nor `sealed` |
| `403 forbidden` | the device is not an owner machine |
| `410 gone` | Apple says the address is dead or no address of this build; the main computer forgets it |
| `429 rate_limited` | the owner's account sent more than about 300 in a minute; the main computer tries again |
| `502 push_failed` | Apple refused it or did not answer |
| `503 not_configured` | the server has no push key |

What Apple shows when the phone cannot open the notice is fixed: the title `Handline` and the body `Something is
waiting for you.` A push that shows something reaches the phone with `mutable-content` and `sealed` beside `aps`, so the
app's notice extension puts the sealed words in place of these. A silent push with `sealed` is a background push, which
wakes the app.

### What is sealed

`sealed` is base64url, no padding, of an HPKE message (RFC 9180, base mode) for the hybrid public key the phone gave with its
push token (`seal_pub`): DHKEM(X-Wing, the X25519 and ML-KEM-768 hybrid), HKDF-SHA256, ChaCha20-Poly1305, no associated data.
The first 1,120 bytes are the encapsulated key and the rest is the ciphertext. A phone that gave no `seal_pub` is sent nothing. The info is `handline notice v1 ` (with the space at its end)
followed by the lowercase hex SHA-256 of the phone's token at its main computer. The account server has never seen that
token, so it cannot make up a notice that opens. The main computer seals only for the key it was given itself, never one from
`GET /v1/devices`.

Inside is JSON, one of two shapes:

- A notice has `{"title", "body", "kind", "id", "ask"?, "subject"?, "quiet"?}`. The `ask` field gives the Notice kind. For a
  permission prompt, `ask: "allow"` offers Allow and Deny. For a proposal, Deny is available and Allow also requires `subject`.
  The subject is the digest from `proposal.list` when the main computer makes the notice. To allow that proposal from the notice,
  the phone sends the same digest with the decision. Prompt text changes and proposals that ask for secret values omit it.
  A tap opens the item named by `kind` and `id`. The kinds are `task`, `comment`, `prompt`, `proposal`, `machine`, and `chat`
  with the agent's key. A notice with
  `quiet: true` has its sound removed by the extension.
- One to take down: `{"withdraw": "<collapse>"}`, the `collapse` the notice was sent with, which iOS keeps as the
  delivered notice's identifier.

`collapse` is base64url, no padding, of HMAC-SHA256 over the notice's id, keyed with the same hex hash, so it says nothing of the notice.
