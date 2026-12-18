#!/usr/bin/env bash
# Builds the iPhone app on this Mac and uploads it to App Store Connect, where it shows in TestFlight once Apple has processed it.
#   tools/testflight.sh <apple team id>
# The App Store Connect API key comes in the environment, never as a file the repo or an agent keeps: ASC_KEY_P8 (the .p8's text),
# ASC_KEY_ID and ASC_ISSUER_ID. It needs the Admin role: automatic signing makes the App IDs, the distribution certificate and
# the profiles with it. Nothing here prints the key.
set -euo pipefail

team="${1:?usage: tools/testflight.sh <apple team id>}"
[[ $team =~ ^[A-Z0-9]{10}$ ]] || { echo "not an Apple team id: $team" >&2; exit 2; }
: "${ASC_KEY_P8:?ASC_KEY_P8 is not set}" "${ASC_KEY_ID:?ASC_KEY_ID is not set}" "${ASC_ISSUER_ID:?ASC_ISSUER_ID is not set}"

root="$(cd "$(dirname "$0")/.." && pwd)"
phone="$root/apps/phone"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
key="$work/AuthKey_$ASC_KEY_ID.p8"
(umask 077 && printf '%s\n' "$ASC_KEY_P8" >"$key")
# Out of the environment before anything runs: xcodebuild prints its environment in each script phase's log.
unset ASC_KEY_P8
grep -q 'BEGIN PRIVATE KEY' "$key" || { echo "ASC_KEY_P8 is not the text of a .p8 file" >&2; exit 2; }
auth=(-allowProvisioningUpdates -authenticationKeyPath "$key" -authenticationKeyID "$ASC_KEY_ID" -authenticationKeyIssuerID "$ASC_ISSUER_ID")

# The build number only has to rise; the time does, with no counter to keep.
build="$(date -u +%Y%m%d%H%M%S)"

pnpm --dir "$phone" run go
CI=1 pnpm --dir "$phone" run prebuild
# Prebuild writes the app's build number as a literal; the notice extension takes CURRENT_PROJECT_VERSION, and the two must match.
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $build" "$phone/ios/Handline/Info.plist"

xcodebuild archive "${auth[@]}" \
  -workspace "$phone/ios/Handline.xcworkspace" -scheme Handline -configuration Release \
  -destination 'generic/platform=iOS' -archivePath "$work/Handline.xcarchive" \
  DEVELOPMENT_TEAM="$team" CODE_SIGN_STYLE=Automatic CURRENT_PROJECT_VERSION="$build"

cat >"$work/export.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>method</key><string>app-store-connect</string>
  <key>destination</key><string>upload</string>
  <key>teamID</key><string>$team</string>
  <key>signingStyle</key><string>automatic</string>
  <key>uploadSymbols</key><true/>
  <key>manageAppVersionAndBuildNumber</key><false/>
</dict>
</plist>
EOF

xcodebuild -exportArchive "${auth[@]}" \
  -archivePath "$work/Handline.xcarchive" -exportOptionsPlist "$work/export.plist" -exportPath "$work/export"

echo "uploaded build $build: it shows in App Store Connect > TestFlight once Apple has processed it"
