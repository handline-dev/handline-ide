#!/usr/bin/env bash
# Build handline-voice, the Mac app's speech helper (tools/voice/*.swift with the iPhone app's Dictation.swift), for one
# architecture: tools/build-voice.sh <arm64|amd64> <outdir>. Writes "<outdir>/handline-voice", ad hoc signed. The app runs it as its
# child, so macOS asks for the microphone in the app's name, with the app's usage lines.
arch="$1"
if [ $# -ne 2 ] || { [ "$arch" != arm64 ] && [ "$arch" != amd64 ]; }; then
    echo "usage: tools/build-voice.sh <arm64|amd64> <outdir>" >&2
    exit 2
fi
[ "$arch" = amd64 ] && arch=x86_64
top="$(cd "$(dirname "$0")/.." && pwd)"
out="$2/handline-voice"
mkdir -p "$2" || exit 1
# Its own usage lines too, inside the binary: macOS before 26 may look for the speech one in the asking process itself.
plist="$(mktemp)" || exit 1
trap 'rm -f "$plist"' EXIT
cat > "$plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>dev.handline.voice</string>
	<key>CFBundleName</key>
	<string>Handline</string>
	<key>NSMicrophoneUsageDescription</key>
	<string>Handline hears you while you hold the microphone button.</string>
	<key>NSSpeechRecognitionUsageDescription</key>
	<string>Handline turns what you say into text on this Mac.</string>
</dict>
</plist>
PLIST
xcrun swiftc -O -swift-version 5 -target "$arch-apple-macos12.0" -o "$out" -Xlinker -sectcreate -Xlinker __TEXT -Xlinker __info_plist \
    -Xlinker "$plist" "$top/tools/voice/main.swift" "$top/tools/voice/Recorder.swift" "$top/apps/phone/modules/handline-link/ios/Dictation.swift" || exit 1
codesign --force --sign - --identifier dev.handline.voice "$out" || exit 1
echo "$out ($arch)"
