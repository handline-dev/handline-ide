# The iPhone app

React Native (Expo) on the shared packages, with the Go client of `go/mobile/phone` in a native module
(`modules/handline-link`). JavaScript draws and holds the state; Go joins clusters, keeps what each one gave, and carries
the messages.

- **Clusters.** A phone joins several and is connected to one at a time, the picked one. `src/clusters.ts` has the list and
  the calls: `join`, `pick`, `leave`.
- **What is kept.** Every entry of a cluster is in the Keychain, on this device only and readable after the first unlock
  (`ios/Keychain.swift`). Nothing of it reaches a file, a log or JavaScript. Deleting the app keeps the entries, so an app
  installed again is still joined.
- **The way to the computer.** Its own door first, and the relay beside it after 300 ms; the first to open is used, and the
  relay is left once the door answers again. A change of the phone's network, or the app coming back to the front, asks the
  computer at once and takes no answer within 2 seconds as gone.

- **The screens.** `src/shell` has the stack, the tabs and the links; `src/requests`, `src/chat`, `src/task`, `src/settings` and
  `src/join` one part each, on `src/ui`. They are drawn here, in React Native: what they show, in which order and words, and
  every read and write comes from `packages/app-core` and `packages/app-data`, colours and type from `packages/tokens`.
- **An answer given with no connection** is kept in the app's storage with its `request_id` until the computer answers it
  (`src/keptAnswers.ts`), so it goes at the next start too. One still in its Undo time goes when the app leaves the front.
- **Links.** `handline://task/<number>` and `handline://chat/<agent's key>` open a task and a chat; `handline://pair?...` fills in
  the paste sheet; `handline://join/<ticket>#...`, or an invite pasted there, opens the invite sheet.
- **The agents' pictures** are the Mac app's, copied into `assets/` by `pictures.mjs` before each start, prebuild and build.

## Build it

For local builds, use a Mac with Xcode and CocoaPods.

    pnpm install
    pnpm --dir apps/phone run go         # the Go framework; again after a change under go/
    pnpm --dir apps/phone run prebuild   # makes ios/ (not in the repo) with its pods, cloned from one shared copy (`pods.mjs`); again after a change to app.json or a native package
    pnpm --dir apps/phone run ios        # builds, installs on a simulator and starts Metro

`pnpm --dir apps/phone run ios --device` builds for a phone, which needs a signing team chosen in Xcode. An app that runs
without Metro is the Release configuration: `pnpm --dir apps/phone run ios --configuration Release`.
A Debug build keeps Metro running and its dev menu can open the React Native DevTools window on the Mac; runs that nobody
watches (agents, tours, films) use Release and stop Metro when they finish.
A run's `ios/build` is 1-3 GB and the installed app no longer needs it: delete it once the app is on the simulator.

`phone-testflight.yml` uploads from main when phone build inputs change. It waits at least an hour between uploads
and uses `tools/testflight.sh --manual` with distribution signing profiles and a Developer API key in the main-only
`phone-testflight` environment.

`tools/testflight.sh <team id>` builds, signs and uploads it to TestFlight by hand, with an Admin App Store Connect API key in
`ASC_KEY_P8`, `ASC_KEY_ID` and `ASC_ISSUER_ID`: the owner runs it as an `hl propose run` with those three as run-only secrets. The team needs one iPhone registered
(Certificates, Identifiers & Profiles > Devices): automatic signing makes a development profile on the way to the upload.

`tools/check.sh` runs its typecheck, lint and unit tests, and the tests of the Go part. A simulator has no camera: paste the
link there, or open it with `xcrun simctl openurl booted '<link>'`.

## Check agent pages

Use a single-port HTTP fixture on an agent's Mac that serves a 10 MiB asset and a WebSocket echo. In the iPhone app,
open the page as both `127.0.0.1` and `localhost`. Check that the complete asset and echo both arrive. The simulator
shares the Mac's network stack, so repeat on a paired physical iPhone to verify the on-device listener.

For the simulator authorization check, keep the page open and request its port from outside the WebView. The listener
should answer 403. In a synthetic fixture, have the page load an image, a credentialed fetch, a redirect and a WebSocket
on an adjacent port. That port should receive no page cookie, and the page's own `document.cookie` should omit it.
HTTPS loopback pages and apps that require cross-port API requests are unsupported.

## What protects a connection

The connection code is Go (`go/mobile/phone`, bound as `Phone.xcframework`), so rebuilding the framework carries the main computer's protocol changes. Only the notice seal has a Swift part.

- Relay: a session is Noise IK over X25519 with an ML-KEM-768 secret mixed in as the pre-shared key. The pairing link carries the key's fingerprint; an older main computer is refused, with no fall back.
- Direct door: Go's TLS 1.3 offers X25519MLKEM768 first, and the phone dials the door with Go, not the system's networking, so it negotiates it with a door built from the same Go. After the handshake the door signs the connection's keying material with its ML-DSA-65 key, and the phone checks that against the fingerprint the link named (`sg`) before any call. A link without `sg` pins the certificate alone.
- Notices: from iOS 26 the phone makes an X-Wing key (`SealKey.swift`, CryptoKit's `XWingMLKEM768X25519`), gives its public key with the push address, and opens the hybrid seal with ChaCha20-Poly1305. Before iOS 26, or for a notice sealed before the key was given, the X25519 key opens it. A hybrid notice is about 1.1 KB larger.
- Cost: a relay handshake of both sides takes about 1 ms on a Mac (`go test ./internal/relay -bench Handshake`); it has not been timed on a phone.
