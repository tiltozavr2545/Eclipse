#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

arch="${1:-$(uname -m)}"
case "$arch" in
  x86_64) go_arch=amd64; suffix=x64 ;;
  arm64) go_arch=arm64; suffix=arm64 ;;
  *) echo "Usage: $0 [x86_64|arm64]" >&2; exit 1 ;;
esac
minimum=14.2

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

stage="$(mktemp -d)"
trap 'rm -rf "${stage}"' EXIT

volume="${stage}/volume"
app="${volume}/Eclipse.app"
mkdir -p "${app}/Contents/MacOS" "${app}/Contents/Resources"

sdk="$(xcrun --sdk macosx --show-sdk-path)"

xcrun --sdk macosx swiftc \
  -target "${arch}-apple-macos${minimum}" \
  -sdk "${sdk}" \
  -module-cache-path "${ECLIPSE_SWIFT_MODULE_CACHE:-${stage}/module-cache}" \
  -O \
  -o "${app}/Contents/MacOS/Eclipse" \
  "${root}/macos/Eclipse.swift"

cp "${root}/macos/Info.plist" "${app}/Contents/Info.plist"
cp "${root}/assets/eclipse.icns" "${app}/Contents/Resources/"

bash "${root}/scripts/stage-moonlight.sh" "${app}" "${root}/dist/sources" "$arch"

(
  cd "${root}"
  export GOOS=darwin GOARCH="$go_arch" CGO_ENABLED=0
  awg="${app}/Contents/Helpers/amneziawg"
  go build -trimpath -o "$awg" github.com/amnezia-vpn/amneziawg-go/v3
  lipo "$awg" -verify_arch "$arch"
  direct="${app}/Contents/Helpers/eclipse-direct"
  go build -trimpath -o "$direct" ./cmd/eclipse-direct
  lipo "$direct" -verify_arch "$arch"
  codesign --force --sign - --timestamp=none "$direct"
  module="$(go list -m -f '{{.Dir}}' github.com/amnezia-vpn/amneziawg-go/v3)"
  cp "$module/LICENSE" "${app}/Contents/Resources/AmneziaWG-LICENSE.txt"
  codesign --force --sign - --timestamp=none "$awg"
  invite="${app}/Contents/Helpers/eclipse-invite"
  go build -trimpath -o "$invite" ./cmd/eclipse-invite
  lipo "$invite" -verify_arch "$arch"
  codesign --force --sign - --timestamp=none "$invite"
)

bash "${root}/scripts/stage-sunshine-macos.sh" "${app}" "$arch"

codesign --force --sign - --timestamp=none "${app}"
codesign --verify --deep --strict "${app}"

executable="$(/usr/libexec/PlistBuddy \
  -c 'Print :CFBundleExecutable' "${app}/Contents/Info.plist")"
test "${executable}" = "Eclipse"

plist_minimum="$(/usr/libexec/PlistBuddy \
  -c 'Print :LSMinimumSystemVersion' "${app}/Contents/Info.plist")"
test "$plist_minimum" = "$minimum"

bundle_id="$(/usr/libexec/PlistBuddy \
  -c 'Print :CFBundleIdentifier' "${app}/Contents/Info.plist")"
test "${bundle_id}" = "com.tiltozavr2545.eclipse"

test "$(lipo -archs "${app}/Contents/MacOS/${executable}")" = "$arch"
test "$(otool -l "${app}/Contents/MacOS/${executable}" | awk '$1 == "minos" {print $2}')" = "$minimum"

IFS=. read -r host_major host_minor _ <<< "$(sw_vers -productVersion)"
if [[ "$(uname -m)" == "$arch" ]] && (( host_major > 14 || (host_major == 14 && host_minor >= 2) )); then
  "${app}/Contents/MacOS/Eclipse" --self-test
fi

ln -s /Applications "${volume}/Applications"

output="${root}/dist/Eclipse-macOS-${suffix}.dmg"
image="${stage}/Eclipse-macOS-${suffix}.dmg"
mkdir -p "$(dirname "${output}")"

hdiutil create \
  -volname 'Eclipse' \
  -srcfolder "${volume}" \
  -fs HFS+ \
  -format UDZO \
  -ov \
  "${image}"

hdiutil verify "${image}"
mv -f "${image}" "${output}"

echo "Created ${output}" >&2
