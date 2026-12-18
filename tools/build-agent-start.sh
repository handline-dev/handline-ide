#!/usr/bin/env bash
# Build Handline Agent.app, the helper agents' programs start through on macOS (tools/agent-start/agent-start.c), for one architecture:
# tools/build-agent-start.sh <arm64|amd64> <outdir>. Writes "<outdir>/Handline Agent.app", ad hoc signed. Its version is the source's
# hash, so the daemon replaces the copy it runs (go/agentctl/agentstart) only when the source changed, and a person's answers to the
# windows it raised stay with it across app updates. The usage lines are what macOS shows in its windows; without one, some asks are
# refused with no window.
arch="$1"
if [ $# -ne 2 ] || { [ "$arch" != arm64 ] && [ "$arch" != amd64 ]; }; then
    echo "usage: tools/build-agent-start.sh <arm64|amd64> <outdir>" >&2
    exit 2
fi
[ "$arch" = amd64 ] && arch=x86_64
src="$(cd "$(dirname "$0")" && pwd)/agent-start/agent-start.c"
app="$2/Handline Agent.app"
rm -rf "$app" && mkdir -p "$app/Contents/MacOS" || exit 1
ver="$(cat "$src" "$0" | shasum -a 256 | cut -c1-12)" || exit 1 # the source and this script, which writes the Info.plist
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>dev.handline.agent</string>
	<key>CFBundleName</key>
	<string>Handline Agent</string>
	<key>CFBundleDisplayName</key>
	<string>Handline Agent</string>
	<key>CFBundleExecutable</key>
	<string>agent-start</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleVersion</key>
	<string>$ver</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSCameraUsageDescription</key>
	<string>An agent's command asks for the camera.</string>
	<key>NSMicrophoneUsageDescription</key>
	<string>An agent's command asks for the microphone.</string>
	<key>NSAudioCaptureUsageDescription</key>
	<string>An agent's command asks to record the Mac's sound.</string>
	<key>NSBluetoothAlwaysUsageDescription</key>
	<string>An agent's command asks for Bluetooth.</string>
	<key>NSAppleEventsUsageDescription</key>
	<string>An agent's command asks to control this app.</string>
	<key>NSLocalNetworkUsageDescription</key>
	<string>An agent's command asks to reach a device on this network.</string>
</dict>
</plist>
PLIST
clang -O2 -arch "$arch" -mmacosx-version-min=12.0 -o "$app/Contents/MacOS/agent-start" "$src" || exit 1
codesign --force --sign - --identifier dev.handline.agent "$app" || exit 1
echo "$app: $ver ($arch)"
