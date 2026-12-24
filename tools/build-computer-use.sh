#!/usr/bin/env bash
# Build Handline Computer Use.app, the helper through which agents read and click inside another Mac app's window
# (native/computer-use-macos, vendored with its licence), for one architecture: tools/build-computer-use.sh <arm64|amd64> <outdir>.
# Writes "<outdir>/Handline Computer Use.app", ad hoc signed under its own identifier; a Developer ID build signs it again with the team's
# before the outer app is sealed (electron-builder signs what the app carries), so the grants macOS keeps for it (Accessibility, Screen
# Recording) belong to that identity and survive an update. The daemon starts it beside the app's own program (Resources/bin).
arch="$1"
if [ $# -ne 2 ] || { [ "$arch" != arm64 ] && [ "$arch" != amd64 ]; }; then
    echo "usage: tools/build-computer-use.sh <arm64|amd64> <outdir>" >&2
    exit 2
fi
[ "$arch" = amd64 ] && arch=x86_64
pkg="$(cd "$(dirname "$0")/.." && pwd)/native/computer-use-macos"
app="$2/Handline Computer Use.app"
swift build -c release --package-path "$pkg" --triple "$arch-apple-macosx" --build-system native || exit 1
bin="$pkg/.build/$arch-apple-macosx/release/handline-computer-use"
rm -rf "$app" && mkdir -p "$app/Contents/MacOS" || exit 1
cp "$bin" "$app/Contents/MacOS/handline-computer-use" && strip -x "$app/Contents/MacOS/handline-computer-use" || exit 1
# The app's own icon, so the helper's row in System Settings is not a blank square.
icon="$(cd "$(dirname "$0")/.." && pwd)/apps/electron/assets/icon.png"
iconset="$(mktemp -d)/AppIcon.iconset" && mkdir -p "$iconset" "$app/Contents/Resources" || exit 1
for size in 16 32 128 256 512; do
    sips -z $size $size "$icon" --out "$iconset/icon_${size}x${size}.png" >/dev/null &&
        sips -z $((size * 2)) $((size * 2)) "$icon" --out "$iconset/icon_${size}x${size}@2x.png" >/dev/null || exit 1
done
iconutil -c icns "$iconset" -o "$app/Contents/Resources/AppIcon.icns" && rm -rf "$(dirname "$iconset")" || exit 1
ver="$(cat "$pkg"/Sources/*/*.swift "$0" | shasum -a 256 | cut -c1-12)" || exit 1
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
	<key>CFBundleIdentifier</key>
	<string>dev.handline.app.computer-use</string>
	<key>CFBundleName</key>
	<string>Handline Computer Use</string>
	<key>CFBundleDisplayName</key>
	<string>Handline Computer Use</string>
	<key>CFBundleExecutable</key>
	<string>handline-computer-use</string>
	<key>CFBundleIconFile</key>
	<string>AppIcon</string>
	<key>CFBundlePackageType</key>
	<string>APPL</string>
	<key>CFBundleShortVersionString</key>
	<string>1.0</string>
	<key>CFBundleVersion</key>
	<string>$ver</string>
	<key>LSMinimumSystemVersion</key>
	<string>13.4</string>
	<key>LSUIElement</key>
	<true/>
	<key>NSAccessibilityUsageDescription</key>
	<string>Handline Computer Use needs Accessibility to read and click inside an app window when an agent is asked to use that app.</string>
	<key>NSScreenCaptureUsageDescription</key>
	<string>Handline Computer Use needs Screen Recording to take a picture of an app window when an agent is asked to use that app.</string>
</dict>
</plist>
PLIST
codesign --force --sign - --identifier dev.handline.app.computer-use "$app" || exit 1
echo "$app: $ver ($arch)"
