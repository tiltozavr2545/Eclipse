#!/usr/bin/env bash
set -euo pipefail

app="${1:?Eclipse.app path required}"
stage="${2:?Sunshine build directory required}"
upstream="$app/Contents/Helpers/Sunshine.app"
binary="$upstream/Contents/MacOS/sunshine"
resources="$upstream/Contents/Resources"
mkdir -p "$(dirname "$binary")" "$resources"

test -x "$stage/sunshine"
test -s "$stage/assets/apps.json"
test -s "$stage/assets/web/index.html"
lipo "$stage/sunshine" -verify_arch x86_64
test "$(otool -arch x86_64 -l "$stage/sunshine" | awk '$1 == "minos" {print $2}')" = "12.0"
otool -arch x86_64 -L "$stage/sunshine" | awk '
  NR > 1 && $1 !~ /^\/(System\/Library|usr\/lib)\// {
    print "External dependency: " $1 > "/dev/stderr"
    incompatible = 1
  }
  END { exit incompatible }
'

ditto "$stage/sunshine" "$binary"
ditto "$stage/assets" "$resources/assets"
cat > "$upstream/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Eclipse Sunshine</string>
  <key>CFBundleDisplayName</key><string>Eclipse Sunshine</string>
  <key>CFBundleIdentifier</key><string>com.tiltozavr2545.eclipse.sunshine</string>
  <key>CFBundleExecutable</key><string>sunshine</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleVersion</key><string>0.23.1</string>
  <key>LSMinimumSystemVersion</key><string>12.0</string>
  <key>NSMicrophoneUsageDescription</key><string>Sunshine uses the selected audio input when you host a stream.</string>
</dict>
</plist>
PLIST
test -s "$stage/Sunshine-LICENSE"
cp "$stage/Sunshine-LICENSE" "$resources/LICENSE"
codesign --force --sign - --timestamp=none "$upstream"
codesign --verify --deep --strict "$upstream"
