#!/bin/sh
# Builds dist/Prosemend.app, the menu bar app in macos/, next to
# dist/prosemend, the program it runs. Needs Xcode's Command Line Tools.
#
# It is signed ad hoc, so macOS asks again for the Accessibility permission
# after each build. SIGN_IDENTITY names a certificate in the keychain to sign
# with instead, which keeps the permission.
set -eu
cd "$(dirname "$0")/.."

VERSION=${VERSION:-$(git describe --tags --always --dirty 2>/dev/null || echo dev)}
swift build -c release --package-path macos --product Prosemend
bin=$(swift build -c release --package-path macos --show-bin-path)

app=dist/Prosemend.app
rm -rf "$app"
mkdir -p "$app/Contents/MacOS"
cp "$bin/Prosemend" "$app/Contents/MacOS/Prosemend"
cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleIdentifier</key><string>io.github.olecve.prosemend</string>
  <key>CFBundleName</key><string>Prosemend</string>
  <key>CFBundleExecutable</key><string>Prosemend</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleShortVersionString</key><string>${VERSION#v}</string>
  <key>CFBundleVersion</key><string>${VERSION#v}</string>
  <key>LSMinimumSystemVersion</key><string>14.0</string>
  <key>LSUIElement</key><true/>
  <key>NSHumanReadableCopyright</key><string>Runs prosemend on this Mac. Texts never leave it.</string>
</dict>
</plist>
PLIST
codesign --force --sign "${SIGN_IDENTITY:--}" "$app"
echo "built $app ($VERSION)"
