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
    pnpm --dir apps/phone run prebuild   # makes ios/ (not in the repo) with its pods; again after a change to app.json or a native package
    pnpm --dir apps/phone run ios        # builds, installs on a simulator and starts Metro

`pnpm --dir apps/phone run ios --device` builds for a phone, which needs a signing team chosen in Xcode. An app that runs
without Metro is the Release configuration: `pnpm --dir apps/phone run ios --configuration Release`.

`phone-testflight.yml` uploads from main when phone build inputs change. It waits at least an hour between uploads
and uses `tools/testflight.sh --manual` with distribution signing profiles and a Developer API key in the main-only
`phone-testflight` environment.

`tools/testflight.sh <team id>` builds, signs and uploads it to TestFlight by hand, with an Admin App Store Connect API key in
`ASC_KEY_P8`, `ASC_KEY_ID` and `ASC_ISSUER_ID`: the owner runs it as an `hl propose run` with those three as run-only secrets. The team needs one iPhone registered
(Certificates, Identifiers & Profiles > Devices): automatic signing makes a development profile on the way to the upload.

`tools/check.sh` runs its typecheck, lint and unit tests, and the tests of the Go part. A simulator has no camera: paste the
link there, or open it with `xcrun simctl openurl booted '<link>'`.
