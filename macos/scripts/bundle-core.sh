#!/bin/sh
set -eu

# Xcode does not start build phases with a login shell, so add where Go and Task are usually installed.
PATH="$PATH:/opt/homebrew/bin:/usr/local/bin:/usr/local/go/bin"
export PATH

for tool in go task; do
    if ! command -v "$tool" >/dev/null 2>&1; then
        echo "error: $tool is not on PATH; building the bundled core needs Go and Task (brew install go go-task)" >&2
        exit 1
    fi
done

repository="$SRCROOT/.."
(cd "$repository" && task build)

helper="$TARGET_BUILD_DIR/$CONTENTS_FOLDER_PATH/Helpers/Inbie Core.app"
rm -rf "$helper"
mkdir -p "$helper/Contents/MacOS"
cp "$repository/bin/inbie" "$helper/Contents/MacOS/inbie"
cp "$SRCROOT/Helper/Info.plist" "$helper/Contents/Info.plist"

# Sign with the app's identity and a fixed identifier, so a signed build keeps the same
# designated requirement and the Keychain keeps trusting the core across builds.
if [ "${CODE_SIGNING_ALLOWED:-NO}" = "YES" ]; then
    codesign --force --sign "${EXPANDED_CODE_SIGN_IDENTITY:--}" --identifier dev.vumht.inbie.core "$helper"
fi
