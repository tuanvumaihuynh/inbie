#!/bin/sh
# Build the Release Inbie.app, signed with an Apple Development identity when one is
# in the keychain, so a Keychain item keeps trusting each new build after one
# "Always Allow". Without an identity it signs ad hoc, and macOS asks again per build.
#
# TEAM_ID picks the team; empty means the team of the first Apple Development identity.
# SIGN=adhoc forces an ad hoc build.
set -eu

derived_data=../bin/Release
team="${TEAM_ID:-}"

if [ "${SIGN:-}" != "adhoc" ] && [ -z "$team" ]; then
    # The team ID is the organizational unit of the certificate's subject.
    team="$(security find-certificate -c "Apple Development:" -p 2>/dev/null |
        openssl x509 -noout -subject -nameopt multiline 2>/dev/null |
        sed -n 's/^ *organizationalUnitName *= *//p' | head -n 1)"
fi

set -- CODE_SIGNING_ALLOWED=YES
if [ "${SIGN:-}" = "adhoc" ] || [ -z "$team" ]; then
    echo "warning: signing ad hoc, so the Keychain asks again for each build" >&2
    set -- "$@" CODE_SIGN_IDENTITY=-
else
    echo "Signing with the Apple Development identity of team $team"
    set -- "$@" CODE_SIGN_STYLE=Manual "CODE_SIGN_IDENTITY=Apple Development" \
        "DEVELOPMENT_TEAM=$team" PROVISIONING_PROFILE_SPECIFIER=
fi

xcodebuild build -quiet -project Inbie.xcodeproj -scheme Inbie -configuration Release \
    -destination "platform=macOS,arch=$(uname -m)" -derivedDataPath "$derived_data" "$@"

app="$(cd "$derived_data/Build/Products/Release" && pwd)/Inbie.app"
codesign --verify --deep --strict "$app"
echo "$app"
