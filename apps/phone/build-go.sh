#!/usr/bin/env bash
# Binds go/mobile/phone as the framework the native module links, for a device and the simulator. gomobile and gobind are the versions
# go/go.mod pins, kept in .gobin.
set -euo pipefail
cd "$(dirname "$0")"
app="$PWD"
export GOBIN="$app/.gobin"
export PATH="$GOBIN:$PATH"
cd ../../go
go install golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind
gomobile bind -target=ios,iossimulator -iosversion=16.4 -trimpath -ldflags='-s -w' \
    -o "$app/modules/handline-link/ios/Phone.xcframework" ./mobile/phone
