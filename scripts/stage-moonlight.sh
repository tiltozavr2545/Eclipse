#!/usr/bin/env bash
set -euo pipefail

export LC_ALL=C
DMG_SHA="d494740eead8ad4e620cdc8feedb56083bc29cabbbeef34cb82585fd87725fa2"
SRC_SHA="696cc470a62e2f2e9b77739d400b389e7578c9510383c08614007c92be49d5b0"
BASE="https://github.com/moonlight-stream/moonlight-qt/releases/download/v6.1.0"

app="${1:?Eclipse.app path required}"
output="${2:?source archive output directory required}"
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

dmg=Moonlight-6.1.0.dmg
source=MoonlightSrc-6.1.0.tar.gz
fetch "$dmg" "$DMG_SHA"
fetch "$source" "$SRC_SHA"
mkdir -p "$mount" "$app/Contents/Helpers" "$app/Contents/Resources" "$output"
hdiutil attach "$work/$dmg" -readonly -nobrowse -mountpoint "$mount" -quiet
mounted=true
moonlight="$mount/Moonlight.app"
binary="$moonlight/Contents/MacOS/Moonlight"
lipo "$binary" -verify_arch x86_64
otool -arch x86_64 -l "$binary" | awk '
  $1 == "minos" {
    seen = 1
    split($2, v, ".")
    if (v[1] > 12 || (v[1] == 12 && (v[2] > 0 || v[3] > 0))) incompatible = 1
  }
  END { exit (!seen || incompatible) }
'
codesign --verify --deep --strict "$moonlight"
ditto "$moonlight" "$app/Contents/Helpers/Moonlight.app"
codesign --verify --deep --strict "$app/Contents/Helpers/Moonlight.app"
tar -xOf "$work/$source" LICENSE > "$app/Contents/Resources/Moonlight-LICENSE.txt"
cp "$work/$source" "$output/$source"
