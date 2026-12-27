#!/usr/bin/env bash
# Builds Keymaster.app for Apple-silicon Macs, with the Liquid Glass icon from
# contrib/macos/Keymaster.icon (made for Apple's Icon Composer). Needs Xcode 26
# or later for the icon.
#
#   scripts/macos_app.sh [version] [directory]     defaults: 0.0.0 build
#
# Like the Linux desktop entry it starts in the home directory: give the
# database an absolute path in the configuration.
set -euo pipefail
cd "$(dirname "$0")/.."

version=${1:-0.0.0}
out=${2:-build}
app="$out/Keymaster.app"
rm -rf "$app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"

CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath \
  -ldflags "-s -w -X github.com/toeirei/keymaster/v2/buildvars.Version=$version" \
  -o "$app/Contents/Resources/keymaster" .

cat > "$app/Contents/MacOS/Keymaster" <<'EOF'
#!/bin/sh
bin="$(cd "$(dirname "$0")/../Resources" && pwd)/keymaster"
cd "$HOME" && exec "$bin" --graphical
EOF
chmod +x "$app/Contents/MacOS/Keymaster"

partial=$(mktemp)
trap 'rm -f "$partial"' EXIT
xcrun actool contrib/macos/Keymaster.icon --compile "$app/Contents/Resources" \
  --app-icon Keymaster --platform macosx --target-device mac \
  --minimum-deployment-target 13.0 --output-partial-info-plist "$partial" >/dev/null

cat > "$app/Contents/Info.plist" <<EOF
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key><string>Keymaster</string>
  <key>CFBundleIdentifier</key><string>io.github.toeirei.keymaster</string>
  <key>CFBundleExecutable</key><string>Keymaster</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>$version</string>
  <key>CFBundleVersion</key><string>$version</string>
  <key>CFBundleIconName</key><string>Keymaster</string>
  <key>CFBundleIconFile</key><string>Keymaster</string>
  <key>LSMinimumSystemVersion</key><string>13.0</string>
  <key>NSHighResolutionCapable</key><true/>
</dict>
</plist>
EOF
codesign --force --sign - "$app/Contents/Resources/keymaster" 2>/dev/null
codesign --force --sign - "$app" 2>/dev/null
echo "$app"
