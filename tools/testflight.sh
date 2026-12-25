#!/usr/bin/env bash
# Builds the iPhone app on this Mac and uploads it to App Store Connect, where it shows in TestFlight once Apple has processed it.
#   tools/testflight.sh <apple team id>  Automatic signing with ASC_KEY_P8 (raw), ASC_KEY_ID and ASC_ISSUER_ID (Admin).
#   tools/testflight.sh --manual         Manual signing with DIST_CERT_P12, PROFILE_APP, PROFILE_NOTICE and PROFILE_SHARE (base64),
#                                       DIST_CERT_PASSWORD and APPLE_API_KEY_P8 (raw), APPLE_API_KEY_ID and APPLE_API_ISSUER (Developer).
set -euo pipefail
set +x

manual=false
team="${1:?usage: tools/testflight.sh <apple team id>|--manual}"
if [[ $team == --manual ]]; then
  manual=true
  team=
  api_p8=${APPLE_API_KEY_P8:?APPLE_API_KEY_P8 is not set}
  api_id=${APPLE_API_KEY_ID:?APPLE_API_KEY_ID is not set}
  api_issuer=${APPLE_API_ISSUER:?APPLE_API_ISSUER is not set}
  cert_data=${DIST_CERT_P12:?DIST_CERT_P12 is not set}
  cert_password=${DIST_CERT_PASSWORD:?DIST_CERT_PASSWORD is not set}
  profile_app_data=${PROFILE_APP:?PROFILE_APP is not set}
  profile_notice_data=${PROFILE_NOTICE:?PROFILE_NOTICE is not set}
  profile_share_data=${PROFILE_SHARE:?PROFILE_SHARE is not set}
else
  [[ $team =~ ^[A-Z0-9]{10}$ ]] || { echo "not an Apple team id" >&2; exit 2; }
  api_p8=${ASC_KEY_P8:?ASC_KEY_P8 is not set}
  api_id=${ASC_KEY_ID:?ASC_KEY_ID is not set}
  api_issuer=${ASC_ISSUER_ID:?ASC_ISSUER_ID is not set}
fi
# xcodebuild records the environment of script phases. Keep all supplied signing and upload inputs out of child processes' environments.
unset ASC_KEY_P8 ASC_KEY_ID ASC_ISSUER_ID APPLE_API_KEY_P8 APPLE_API_KEY_ID APPLE_API_ISSUER
unset DIST_CERT_P12 DIST_CERT_PASSWORD PROFILE_APP PROFILE_NOTICE PROFILE_SHARE
[[ $api_id =~ ^[A-Za-z0-9]+$ ]] || { echo "invalid App Store Connect key ID" >&2; exit 2; }

root="$(cd "$(dirname "$0")/.." && pwd)"
phone="$root/apps/phone"
work="$(mktemp -d)"
keychain=
old_keychains=()
installed_profiles=()
cleanup() {
  if [ -n "$keychain" ]; then
    if [ "${#old_keychains[@]}" -gt 0 ]; then security list-keychains -d user -s "${old_keychains[@]}" || true; fi
    security delete-keychain "$keychain" >/dev/null 2>&1 || true
  fi
  if [ "${#installed_profiles[@]}" -gt 0 ]; then rm -f "${installed_profiles[@]}"; fi
  rm -rf "$work"
}
trap cleanup EXIT
trap 'exit 130' INT
trap 'exit 143' TERM

key="$work/AuthKey_$api_id.p8"
(umask 077 && printf '%s\n' "$api_p8" >"$key")
unset api_p8
grep -q 'BEGIN PRIVATE KEY' "$key" || { echo "the App Store Connect key is not the text of a .p8 file" >&2; exit 2; }
auth=(-allowProvisioningUpdates -authenticationKeyPath "$key" -authenticationKeyID "$api_id" -authenticationKeyIssuerID "$api_issuer")

read_profile() {
  security cms -D -i "$work/$1.mobileprovision" -o "$work/$1.plist"
}

profile_field() {
  /usr/libexec/PlistBuddy -c "Print :$2" "$work/$1.plist"
}

install_profile() {
  local profile="$1" uuid="$2"
  [[ $uuid =~ ^[A-Fa-f0-9-]{36}$ ]] || { echo "invalid provisioning profile UUID" >&2; exit 2; }
  local directory="$HOME/Library/Developer/Xcode/UserData/Provisioning Profiles"
  local destination="$directory/$uuid.mobileprovision"
  mkdir -p "$directory"
  [ ! -e "$destination" ] || { echo "the $profile provisioning profile is already installed" >&2; exit 2; }
  installed_profiles+=("$destination")
  cp "$work/$profile.mobileprovision" "$destination"
}

set_up_manual_signing() {
  printf '%s' "$cert_data" | base64 -D >"$work/distribution.p12"
  printf '%s' "$profile_app_data" | base64 -D >"$work/app.mobileprovision"
  printf '%s' "$profile_notice_data" | base64 -D >"$work/notice.mobileprovision"
  printf '%s' "$profile_share_data" | base64 -D >"$work/share.mobileprovision"
  unset cert_data profile_app_data profile_notice_data profile_share_data
  read_profile app
  read_profile notice
  read_profile share
  team="$(profile_field app TeamIdentifier:0)"
  [[ $team =~ ^[A-Z0-9]{10}$ && $team == "$(profile_field notice TeamIdentifier:0)" && $team == "$(profile_field share TeamIdentifier:0)" ]] ||
    { echo "the provisioning profiles need the same Apple team" >&2; exit 2; }
  app_profile="$(profile_field app UUID)"
  notice_profile="$(profile_field notice UUID)"
  share_profile="$(profile_field share UUID)"
  app_identifier="$(profile_field app Entitlements:application-identifier)"
  notice_identifier="$(profile_field notice Entitlements:application-identifier)"
  share_identifier="$(profile_field share Entitlements:application-identifier)"
  app_bundle="${app_identifier#*.}"
  notice_bundle="${notice_identifier#*.}"
  share_bundle="${share_identifier#*.}"
  install_profile app "$app_profile"
  install_profile notice "$notice_profile"
  install_profile share "$share_profile"

  local existing
  existing="$(security list-keychains -d user)"
  while IFS= read -r path; do
    [ -z "$path" ] || old_keychains+=("$path")
  done < <(printf '%s\n' "$existing" | sed -E 's/^[[:space:]]*"([^"]*)"[[:space:]]*$/\1/')
  local keychain_password
  keychain_password="$(openssl rand -hex 32)"
  keychain="$work/testflight.keychain-db"
  security create-keychain -p "$keychain_password" "$keychain"
  security set-keychain-settings -lut 3600 "$keychain"
  security unlock-keychain -p "$keychain_password" "$keychain"
  security import "$work/distribution.p12" -k "$keychain" -P "$cert_password" -T /usr/bin/codesign >/dev/null
  unset cert_password
  rm -f "$work/distribution.p12"
  security set-key-partition-list -S apple-tool:,apple:,codesign: -s -k "$keychain_password" "$keychain" >/dev/null
  security list-keychains -d user -s "$keychain" ${old_keychains[@]+"${old_keychains[@]}"}
}

configure_manual_targets() {
  local project="$phone/ios/Handline.xcodeproj/project.pbxproj"
  plutil -convert json -o "$work/project.json" "$project"
  node - "$work/project.json" "$team" "$app_bundle" "$app_profile" "$notice_bundle" "$notice_profile" "$share_bundle" "$share_profile" "$work/export.json" <<'EOF'
const fs = require('node:fs');
const [projectPath, team, appBundle, appProfile, noticeBundle, noticeProfile, shareBundle, shareProfile, exportPath] = process.argv.slice(2);
const project = JSON.parse(fs.readFileSync(projectPath, 'utf8'));
const objects = project.objects;
const projectObject = objects[project.rootObject];
const profiles = { [appBundle]: appProfile, [noticeBundle]: noticeProfile, [shareBundle]: shareProfile };
const matched = new Set();
for (const targetId of projectObject.targets) {
  const target = objects[targetId];
  const configs = objects[target.buildConfigurationList].buildConfigurations;
  for (const id of configs) {
    const config = objects[id];
    if (config.name !== 'Release') continue;
    const settings = config.buildSettings;
    const bundle = settings.PRODUCT_BUNDLE_IDENTIFIER;
    const profile = profiles[bundle];
    if (!profile) continue;
    matched.add(bundle);
    const targetAttributes = projectObject.attributes.TargetAttributes[targetId] ??= {};
    targetAttributes.ProvisioningStyle = 'Manual';
    targetAttributes.DevelopmentTeam = team;
    settings.DEVELOPMENT_TEAM = team;
    settings.CODE_SIGN_STYLE = 'Manual';
    settings.CODE_SIGN_IDENTITY = 'Apple Distribution';
    settings.PROVISIONING_PROFILE_SPECIFIER = profile;
  }
}
if (matched.size !== 3) throw new Error('The profiles must match the iPhone app, notice extension and share extension targets.');
fs.writeFileSync(projectPath, JSON.stringify(project));
fs.writeFileSync(exportPath, JSON.stringify({
  method: 'app-store-connect',
  destination: 'export',
  teamID: team,
  signingStyle: 'manual',
  signingCertificate: 'Apple Distribution',
  provisioningProfiles: profiles,
  manageAppVersionAndBuildNumber: false,
}));
EOF
  plutil -convert xml1 -o "$project" "$work/project.json"
  plutil -convert xml1 -o "$work/export.plist" "$work/export.json"
  /usr/libexec/PlistBuddy -c 'Set :aps-environment production' "$phone/ios/Handline/Handline.entitlements"
}

# The build number only has to rise; the time does, with no counter to keep.
build="$(date -u +%Y%m%d%H%M%S)"

pnpm --dir "$phone" run go
CI=1 pnpm --dir "$phone" run prebuild
# Prebuild writes the app's build number as a literal; the extensions take CURRENT_PROJECT_VERSION, and all must match.
/usr/libexec/PlistBuddy -c "Set :CFBundleVersion $build" "$phone/ios/Handline/Info.plist"

if "$manual"; then
  set_up_manual_signing
  configure_manual_targets
  xcodebuild archive -workspace "$phone/ios/Handline.xcworkspace" -scheme Handline -configuration Release \
    -destination 'generic/platform=iOS' -archivePath "$work/Handline.xcarchive" CURRENT_PROJECT_VERSION="$build"
  xcodebuild -exportArchive -archivePath "$work/Handline.xcarchive" -exportOptionsPlist "$work/export.plist" -exportPath "$work/export"
  packages=("$work/export"/*.ipa)
  [ "${#packages[@]}" -eq 1 ] && [ -f "${packages[0]}" ] || { echo "expected one exported iPhone IPA" >&2; exit 1; }
  xcrun altool --upload-package "${packages[0]}" --wait --api-key "$api_id" --api-issuer "$api_issuer" --p8-file-path "$key"
  echo "Apple processed TestFlight build $build"
  exit 0
fi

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
