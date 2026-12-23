// The installable app, one architecture at a time (package.ts passes --arm64 or --x64). A Developer ID (CSC_LINK and CSC_KEY_PASSWORD, or CSC_NAME;
// APPLE_API_KEY, _ID and _ISSUER to notarize) lets macOS keep a permission, screen recording among them, across an update: an ad-hoc signature
// (ad-hoc-sign.mjs, with no certificate) names the exact build.
import fs from 'node:fs';
import { createRequire } from 'node:module';
import process from 'node:process';

const developerId = !!(process.env.CSC_LINK || process.env.CSC_NAME);
// Where package.ts put this architecture's daemon and CLI (tools/build-darwin.sh).
const repo = process.env.HANDLINE_REPO;
const bin = process.env.HANDLINE_BIN ?? '../../dist/darwin';

export default {
  appId: 'dev.handline.app',
  // electron-builder cannot read the version from a range under pnpm.
  electronVersion: createRequire(import.meta.url)('electron/package.json').version,
  productName: 'Handline',
  directories: { output: 'release' },
  // A checkout's speech helper (build.ts) stays out: the bundle carries the one built for its architecture.
  files: ['dist/**', '!dist/handline-voice', 'assets/**', 'package.json'],
  // The web build, and the daemon, CLI and tmux that `tools/build-darwin.sh` and `tools/build-tmux.sh` made: main.ts finds them under Resources when the app is packaged.
  extraResources: [
    { from: '../web/dist', to: 'web' },
    { from: `${bin}/handlined`, to: 'bin/handlined' },
    { from: `${bin}/hl`, to: 'bin/hl' },
    // tmux, built with libevent inside (tools/build-tmux.sh), for a Mac that has none: the daemon finds it after the system's (go/kit/paths/carried.go).
    { from: `${bin}/tmux`, to: 'bin/tmux' },
    // Handline Agent, the helper every agent's program starts through so macOS asks for it under its own name (tools/build-agent-start.sh).
    { from: `${bin}/Handline Agent.app`, to: 'bin/Handline Agent.app' },
    // Handline Computer Use, the helper that reads and clicks inside another app's window for an agent (tools/build-computer-use.sh). It holds the
    // Accessibility and Screen Recording grants under its own identifier, and the daemon starts it from this folder.
    { from: `${bin}/Handline Computer Use.app`, to: 'bin/Handline Computer Use.app' },
    // The speech helper (tools/build-voice.sh): push-to-talk and reading aloud with macOS's own speech (src/voice-app.ts).
    { from: `${bin}/handline-voice`, to: 'bin/handline-voice' },
    // The natural voice's addon and its dylibs (package.ts copies them on Apple silicon); the model itself downloads on first use.
    ...(fs.existsSync(`${bin}/sherpa`) ? [{ from: `${bin}/sherpa`, to: 'bin/sherpa' }] : []),
    { from: `${bin}/licenses`, to: 'licenses' },
  ],
  // The link page's Open in the Handline app opens handline://pair links in this app (main.ts open-url).
  protocols: [{ name: 'Handline pairing link', schemes: ['handline'] }],
  npmRebuild: false,
  // A certificate that is named but not found fails the build instead of making an unsigned app.
  forceCodeSigning: developerId,
  afterSign: 'ad-hoc-sign.mjs',
  mac: {
    category: 'public.app-category.developer-tools',
    icon: 'assets/icon.png',
    artifactName: 'Handline-${version}-${arch}-mac.${ext}',
    target: ['dmg', 'zip'],
    // Undefined: electron-builder finds the certificate's identity. Null: it leaves the app unsigned and the afterSign hook signs it ad hoc.
    identity: developerId ? undefined : null,
    hardenedRuntime: developerId,
    notarize: developerId,
    entitlements: developerId ? 'assets/entitlements.mac.plist' : undefined,
    entitlementsInherit: developerId ? 'assets/entitlements.mac.plist' : undefined,
    // What macOS shows when the speech helper, which runs as the app's child, first asks.
    extendInfo: {
      NSMicrophoneUsageDescription: 'Handline hears you while you hold the microphone button.',
      NSSpeechRecognitionUsageDescription: 'Handline turns what you say into text on this Mac.',
    },
  },
  dmg: { sign: false, artifactName: 'Handline-${version}-${arch}.${ext}' },
  // A release build (.github/workflows/mac-release.yml) names its repo and channel: electron-builder writes latest-mac.yml beside the zip
  // (package.ts renames it for the channel), and the app finds its channel's newest release from its own package.json (src/pkg-update-app.ts).
  publish: repo ? { provider: 'generic', url: `https://github.com/${repo}/releases` } : undefined,
  extraMetadata: repo ? { handlineRepo: repo, handlineChannel: process.env.HANDLINE_CHANNEL } : undefined,
};
