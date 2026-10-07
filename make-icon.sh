#!/usr/bin/env bash
# Regenerates the app icon for both apps. Re-run whenever the design changes.
#
#   Tools/icon-generator  →  Resources/AppIcon.icon        (Icon Composer bundle)
#   actool                →  Resources/Assets.car          (layered icon, macOS 26+)
#                            Resources/AppIcon.icns        (flattened, macOS 14–15 + Finder tools)
#                            Resources/AppIcon.png         (1024 px preview)
#   copy                  →  MovieStatsPhone/…/AppIcon.icon (Xcode compiles it for iOS itself)
#
# Needs full Xcode selected: `actool` isn't part of the Command Line Tools.
# build-app.sh only copies the committed outputs, so it still works under CLT.
set -euo pipefail

cd "$(dirname "$0")"

ICON="Resources/AppIcon.icon"
PHONE_ICON="MovieStatsPhone/MovieStatsPhone/AppIcon.icon"
WORK="$(mktemp -d)"
trap 'rm -rf "${WORK}"' EXIT

if ! xcrun -f actool >/dev/null 2>&1; then
  echo "error: actool not found — select full Xcode first: sudo xcode-select -s /Applications/Xcode.app" >&2
  exit 1
fi

echo "==> rendering ${ICON}"
swiftc -O Tools/icon-generator/main.swift -o "${WORK}/icon-generator"
"${WORK}/icon-generator" "${ICON}"

echo "==> compiling for macOS"
mkdir -p "${WORK}/mac"
xcrun actool "${ICON}" --compile "${WORK}/mac" \
  --platform macosx --minimum-deployment-target 14.0 \
  --app-icon AppIcon --standalone-icon-behavior all \
  --output-partial-info-plist "${WORK}/mac/partial.plist" \
  --errors --warnings --output-format human-readable-text
cp "${WORK}/mac/Assets.car" Resources/Assets.car
cp "${WORK}/mac/AppIcon.icns" Resources/AppIcon.icns

echo "==> extracting preview PNG"
iconutil --convert iconset Resources/AppIcon.icns --output "${WORK}/preview.iconset"
cp "${WORK}/preview.iconset/icon_512x512@2x.png" Resources/AppIcon.png

if [[ -d "$(dirname "${PHONE_ICON}")" ]]; then
  echo "==> copying bundle into the iPhone project"
  rm -rf "${PHONE_ICON}"
  cp -R "${ICON}" "${PHONE_ICON}"
fi

echo "==> done"
