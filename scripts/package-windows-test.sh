#!/usr/bin/env bash
set -euo pipefail
export LC_ALL=C

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT
payload="$work/payload"
mkdir -p "$payload/Moonlight" "$payload/AmneziaWG" "$root/dist"

fetch() {
  local name="$1" digest="$2" url="$3" cache="${ECLIPSE_WINDOWS_CACHE_DIR:-}"
  if [[ -n "$cache" && -f "$cache/$name" ]]; then
    cp "$cache/$name" "$work/$name"
  else
    curl -fsSL --retry 3 "$url/$name" -o "$work/$name"
  fi
  printf '%s  %s\n' "$digest" "$work/$name" | shasum -a 256 -c
}

sunshine=Sunshine-Windows-AMD64-lite.zip
moonlight=MoonlightPortable-x64-6.2.0.zip
awg=amneziawg-amd64-3.1.0.msi
fetch "$sunshine" 233008e46f4c0e501a586cbfd6c4fd4a4c0d414a0b5fc7f13c070eb92ec3824b https://github.com/SunshineStream/Sunshine/releases/download/v2026.914.233613
fetch "$moonlight" 6f91d268b41ed5ca8066d9d7578dc403b8db190991ff48f00b1700465f8f7ebf https://github.com/moonlight-stream/moonlight-qt/releases/download/v6.2.0
fetch "$awg" a1b48ea8699cd347832a3691d832004574ef8ad65bcf887611ac8acb99b7de8b https://github.com/amnezia-vpn/amneziawg-windows-client/releases/download/3.1.0
unzip -q "$work/$sunshine" -d "$payload"
unzip -q "$work/$moonlight" -d "$payload/Moonlight"
cp "$work/$awg" "$payload/AmneziaWG/"
cp "$root/windows/Eclipse.cmd" "$payload/"
cp "$root/windows/sunshine-test.conf" "$payload/Sunshine/eclipse-test.conf"
cp "$root/docs/windows-test.md" "$payload/Readme.md"
(cd "$root"
  export GOOS=windows GOARCH=amd64 CGO_ENABLED=0
  go build -trimpath -o "$payload/eclipse-signal.exe" ./cmd/eclipse-signal
  go build -trimpath -o "$payload/eclipse-invite.exe" ./cmd/eclipse-invite
)
(cd "$payload" && zip -q -r "$work/payload.zip" .)
cp "$root/windows/setup.go" "$work/setup.go"
(cd "$work" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o "$root/dist/Eclipse-Windows-x64-Test.exe" setup.go)
