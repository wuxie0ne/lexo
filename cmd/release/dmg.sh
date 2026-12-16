#!/bin/bash
set -euo pipefail

volume=$1
dmg=$2
app="$volume/Lexo.app"
identity=${MACOS_SIGN_IDENTITY:-}
profile=${MACOS_NOTARY_PROFILE:-}

if [[ -z "$identity" && -z "$profile" ]]; then
  echo "Warning: ad-hoc signing only. Gatekeeper may block this unnotarized build." >&2
  codesign --force --sign - "$app"
elif [[ -z "$identity" || -z "$profile" ]]; then
  echo "Set both MACOS_SIGN_IDENTITY and MACOS_NOTARY_PROFILE for distribution." >&2
  exit 1
else
  codesign --force --options runtime --timestamp --sign "$identity" "$app"
fi
codesign --verify --strict --verbose "$app"
hdiutil create -volname Lexo -srcfolder "$volume" -fs HFS+ -format UDZO "$dmg"

if [[ -n "$profile" ]]; then
  codesign --timestamp --sign "$identity" "$dmg"
  xcrun notarytool submit "$dmg" --keychain-profile "$profile" --wait
  xcrun stapler staple "$dmg"
  xcrun stapler validate "$dmg"
  spctl --assess --type open --context context:primary-signature "$dmg"
fi
hdiutil verify "$dmg"
