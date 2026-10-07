#!/usr/bin/env bash
# Build MovieStats as a proper .app bundle so macOS treats it as a regular
# windowed app. Works with just the Command Line Tools — no full Xcode needed.
# Output: ./MovieStats.app
set -euo pipefail

CONFIG="${CONFIG:-release}"
APP_NAME="MovieStats"
BUNDLE_ID="com.python21.MovieStats"
APP_DIR="${APP_NAME}.app"

cd "$(dirname "$0")"

# The macOS 27 SDK makes `@State` a macro whose plugin only ships inside Xcode,
# so it never builds under the Command Line Tools. `@ViewState` (ViewState.swift)
# is the drop-in. Vendor/ is checked too: the vendored packages carry the same patch.
if grep -rnE '^[^/]*@State([^A-Za-z0-9_]|$)' Sources/ Vendor/ >/dev/null; then
  echo "error: '@State' does not build with the Command Line Tools; use '@ViewState' instead:" >&2
  grep -rnE '^[^/]*@State([^A-Za-z0-9_]|$)' Sources/ Vendor/ >&2
  exit 1
fi

echo "==> swift build -c ${CONFIG}"
swift build -c "${CONFIG}"

BIN_PATH="$(swift build -c "${CONFIG}" --show-bin-path)/${APP_NAME}"
if [[ ! -x "${BIN_PATH}" ]]; then
  echo "Built binary not found at ${BIN_PATH}" >&2
  exit 1
fi

echo "==> assembling ${APP_DIR}"
rm -rf "${APP_DIR}"
mkdir -p "${APP_DIR}/Contents/MacOS"
mkdir -p "${APP_DIR}/Contents/Resources"
cp "${BIN_PATH}" "${APP_DIR}/Contents/MacOS/${APP_NAME}"

# App icon, as compiled by ./make-icon.sh: Assets.car carries the layered
# Liquid Glass icon (macOS 26+), AppIcon.icns the flattened fallback.
if [[ -f Resources/Assets.car && -f Resources/AppIcon.icns ]]; then
  cp Resources/Assets.car "${APP_DIR}/Contents/Resources/Assets.car"
  cp Resources/AppIcon.icns "${APP_DIR}/Contents/Resources/AppIcon.icns"
else
  echo "WARNING: Resources/Assets.car or AppIcon.icns not found — run ./make-icon.sh" >&2
fi

# Bundled ffprobe — used to read codec/resolution/HDR/track info per movie.
if [[ ! -x Resources/ffprobe ]]; then
  echo "==> fetching ffprobe (one-time)"
  ./Tools/fetch-ffprobe.sh
fi
cp Resources/ffprobe "${APP_DIR}/Contents/Resources/ffprobe"
chmod +x "${APP_DIR}/Contents/Resources/ffprobe"

cat >"${APP_DIR}/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleName</key>
  <string>${APP_NAME}</string>
  <key>CFBundleDisplayName</key>
  <string>Movie Stats</string>
  <key>CFBundleIdentifier</key>
  <string>${BUNDLE_ID}</string>
  <key>CFBundleExecutable</key>
  <string>${APP_NAME}</string>
  <key>CFBundlePackageType</key>
  <string>APPL</string>
  <key>CFBundleShortVersionString</key>
  <string>0.1.0</string>
  <key>CFBundleVersion</key>
  <string>1</string>
  <key>LSMinimumSystemVersion</key>
  <string>14.0</string>
  <key>NSHighResolutionCapable</key>
  <true/>
  <key>CFBundleIconFile</key>
  <string>AppIcon</string>
  <key>CFBundleIconName</key>
  <string>AppIcon</string>
  <key>LSApplicationCategoryType</key>
  <string>public.app-category.video</string>
  <key>NSHumanReadableCopyright</key>
  <string>© $(date +%Y) Andrew Nowicki</string>
  <key>CFBundleDevelopmentRegion</key>
  <string>en</string>
</dict>
</plist>
PLIST

# Ad-hoc signature is enough for a personal, non-distributed app.
# Sign the nested ffprobe first so the outer bundle's signature stays valid.
echo "==> codesigning (ad-hoc)"
codesign --force --sign - "${APP_DIR}/Contents/Resources/ffprobe"
codesign --force --sign - --identifier "${BUNDLE_ID}" "${APP_DIR}"

echo "==> done: $(pwd)/${APP_DIR}"
echo "    run it with:  open ${APP_DIR}"
