#!/usr/bin/env bash
set -euo pipefail

export LC_ALL=C
DMG_SHA="43617e5210d53968fcfb4a46526d1625a9056c6fe97e731673c31193dae776fc"
SRC_SHA="217afac54e4f8734f3d97b32cb8c8b46b677e87f25b77c945343dd06f359e189"
BASE="https://github.com/moonlight-stream/moonlight-qt/releases/download/v6.2.0"

app="${1:?Eclipse.app path required}"
output="${2:?source archive output directory required}"
arch="${3:?Mac architecture required}"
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
  local name="$1" digest="$2"
  local cache="${ECLIPSE_MOONLIGHT_CACHE_DIR:-}"
  if [[ -n "$cache" && -f "$cache/$name" ]]; then
    cp "$cache/$name" "$work/$name"
  else
    curl -fsSL --retry 3 "$BASE/$name" -o "$work/$name"
  fi
  printf '%s  %s\n' "$digest" "$work/$name" | shasum -a 256 -c
}

dmg=Moonlight-6.2.0.dmg
source=MoonlightSrc-6.2.0.tar.gz
fetch "$dmg" "$DMG_SHA"
fetch "$source" "$SRC_SHA"
mkdir -p "$mount" "$app/Contents/Helpers" "$app/Contents/Resources" "$output"
hdiutil attach "$work/$dmg" -readonly -nobrowse -mountpoint "$mount" -quiet
mounted=true
moonlight="$mount/Moonlight.app"
binary="$moonlight/Contents/MacOS/Moonlight"
lipo "$binary" -verify_arch "$arch"
otool -arch "$arch" -l "$binary" | awk '
  $1 == "minos" {
    seen = 1
    split($2, v, ".")
    if (v[1] > 14 || (v[1] == 14 && (v[2] > 2 || (v[2] == 2 && v[3] > 0)))) incompatible = 1
  }
  END { exit (!seen || incompatible) }
'
bundle="$app/Contents/Helpers/Moonlight.app"
ditto "$moonlight" "$bundle"
codesign --force --deep --sign - --timestamp=none --preserve-metadata=entitlements "$bundle"
codesign --verify --deep --strict "$bundle"
tar -xOf "$work/$source" LICENSE > "$app/Contents/Resources/Moonlight-LICENSE.txt"
cp "$work/$source" "$output/$source"
