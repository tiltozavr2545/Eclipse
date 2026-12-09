#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

app="${1:?Eclipse.app path required}"
arch="${2:?Mac architecture required}"
base=https://github.com/SunshineStream/Sunshine/releases/download/v2026.914.233613
case "$arch" in
  x86_64) digest=764b11674babac0cd838c2883359207a481c462f355ccbfd1ec91f6d44672101 ;;
  arm64) digest=795f03a389c5726f9a7b15f501dc1ddf204b442cae565859ac83aae027a9e07c ;;
  *) echo "Unsupported Mac architecture: $arch" >&2; exit 1 ;;
esac

work="$(mktemp -d)"
mount="$work/mount"
mounted=false
cleanup() {
  if "$mounted"; then
    hdiutil detach "$mount" -quiet || return
  fi
  rm -rf "$work"
}
trap cleanup EXIT

fetch() {
  local name="$1" digest="$2" url="$3" cache="${ECLIPSE_SUNSHINE_CACHE_DIR:-}"
  if [[ -n "$cache" && -f "$cache/$name" ]]; then
    cp "$cache/$name" "$work/$name"
  else
    curl -fsSL --retry 3 "$url" -o "$work/$name"
  fi
  printf '%s  %s\n' "$digest" "$work/$name" | shasum -a 256 -c
}

dmg="Sunshine-macOS-$arch.dmg"
fetch "$dmg" "$digest" "$base/$dmg"
fetch Sunshine-LICENSE 3972dc9744f6499f0f9b2dbf76696f2ae7ad8af9b23dde66d6af86c9dfb36986 \
  https://raw.githubusercontent.com/SunshineStream/Sunshine/v2026.914.233613/LICENSE
mkdir -p "$mount" "$app/Contents/Helpers" "$app/Contents/Resources"
hdiutil attach "$work/$dmg" -readonly -nobrowse -mountpoint "$mount" -quiet
mounted=true
sunshine="$mount/Sunshine.app"
binary="$sunshine/Contents/MacOS/Sunshine"
test -x "$binary"
test -s "$sunshine/Contents/Resources/assets/apps.json"
lipo "$binary" -verify_arch "$arch"
test "$(otool -arch "$arch" -l "$binary" | awk '$1 == "minos" {print $2}')" = "14.2"
bundle="$app/Contents/Helpers/Sunshine.app"
ditto "$sunshine" "$bundle"
# The release checksum authenticates the copied bundle before local signing.
codesign --force --deep --sign - --timestamp=none --preserve-metadata=entitlements "$bundle"
codesign --verify --deep --strict "$bundle"
cp "$work/Sunshine-LICENSE" "$app/Contents/Resources/Sunshine-LICENSE.txt"
