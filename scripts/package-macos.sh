#!/usr/bin/env bash
set -euo pipefail

# ---------------------------------------------------------------------------
# Build a minimal native macOS x86_64 viewer prototype and package it as a
# verified DMG.  Run from any working directory; all paths are repo-relative.
#
# Requirements:  Xcode command-line tools (swiftc), macOS 12+ SDK.
# ---------------------------------------------------------------------------

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

stage="$(mktemp -d)"
trap 'rm -rf "${stage}"' EXIT

volume="${stage}/volume"
app="${volume}/Eclipse.app"
mkdir -p "${app}/Contents/MacOS" "${app}/Contents/Resources"

x86_64_sdk="$(xcrun --sdk macosx --show-sdk-path)"

xcrun --sdk macosx swiftc \
  -target x86_64-apple-macos12.0 \
  -sdk "${x86_64_sdk}" \
  -module-cache-path "${ECLIPSE_SWIFT_MODULE_CACHE:-${stage}/module-cache}" \
  -O \
  -o "${app}/Contents/MacOS/Eclipse" \
  "${root}/macos/Eclipse.swift"

cp "${root}/macos/Info.plist" "${app}/Contents/Info.plist"

bash "${root}/scripts/stage-moonlight.sh" "${app}" "${root}/dist"

(
  cd "${root}/experiments/tunnel"
  export GOTOOLCHAIN=go1.25.0 GOOS=darwin GOARCH=amd64 CGO_ENABLED=0
  awg="${app}/Contents/Helpers/amneziawg"
  go build -trimpath -o "$awg" github.com/amnezia-vpn/amneziawg-go/v3
  lipo "$awg" -verify_arch x86_64
  test "$(otool -l "$awg" | awk '$1 == "minos" {print $2}')" = "12.0"
  "$awg" --version
  module="$(go list -m -f '{{.Dir}}' github.com/amnezia-vpn/amneziawg-go/v3)"
  cp "$module/LICENSE" "${app}/Contents/Resources/AmneziaWG-LICENSE.txt"
  codesign --force --sign - --timestamp=none "$awg"
)

(
  cd "${root}"
  export GOTOOLCHAIN=go1.25.0 GOOS=darwin GOARCH=amd64 CGO_ENABLED=0
  invite="${app}/Contents/Helpers/eclipse-invite"
  go build -trimpath -o "$invite" ./cmd/eclipse-invite
  lipo "$invite" -verify_arch x86_64
  test "$(otool -l "$invite" | awk '$1 == "minos" {print $2}')" = "12.0"
  codesign --force --sign - --timestamp=none "$invite"
)

if [[ -n "${ECLIPSE_SUNSHINE_STAGE:-}" ]]; then
  bash "${root}/scripts/stage-sunshine-macos.sh" "${app}" "${ECLIPSE_SUNSHINE_STAGE}"
fi

codesign --force --sign - --timestamp=none "${app}"
codesign --verify --deep --strict "${app}"

executable="$(/usr/libexec/PlistBuddy \
  -c 'Print :CFBundleExecutable' "${app}/Contents/Info.plist")"
test "${executable}" = "Eclipse"

minimum="$(/usr/libexec/PlistBuddy \
  -c 'Print :LSMinimumSystemVersion' "${app}/Contents/Info.plist")"
test "${minimum}" = "12.0"

bundle_id="$(/usr/libexec/PlistBuddy \
  -c 'Print :CFBundleIdentifier' "${app}/Contents/Info.plist")"
test "${bundle_id}" = "com.tiltozavr2545.eclipse"

test "$(lipo -archs "${app}/Contents/MacOS/${executable}")" = "x86_64"
test "$(otool -l "${app}/Contents/MacOS/${executable}" | awk '$1 == "minos" {print $2}')" = "12.0"

"${app}/Contents/MacOS/Eclipse" --self-test

ln -s /Applications "${volume}/Applications"

output="${root}/dist/eclipse-viewer-preview-macos-x64.dmg"
if [[ -n "${ECLIPSE_SUNSHINE_STAGE:-}" ]]; then
  output="${root}/dist/eclipse-host-guest-test-macos-x64.dmg"
fi
mkdir -p "$(dirname "${output}")"

hdiutil create \
  -volname 'Eclipse' \
  -srcfolder "${volume}" \
  -fs HFS+ \
  -format UDZO \
  -ov \
  "${output}"

hdiutil verify "${output}"

echo "Created ${output}" >&2
