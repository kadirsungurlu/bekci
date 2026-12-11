#!/bin/sh
# CI araçları: sabit sürüm + SHA-256 doğrulamalı indirme (brew yerine; GUV2-O8).
# Kullanım (GitHub Actions, macOS): sh ci/araclar.sh  -> araçlar $RUNNER_TEMP/araclar altında, PATH'e eklenir.
set -eu
XCODEGEN_SURUM=2.49.1
XCODEGEN_SHA=85a9fc411a8d0c1679093b9cd56f6cc4d6b360758eb8a0819cc730e10730f63b
XCBEAUTIFY_SURUM=3.2.1
XCBEAUTIFY_SHA=87fdbe786f71d7b2ee28c5c1ca97087587292f2c5c6f9e721cf02db8b2a3c241

dir="${RUNNER_TEMP:?}/araclar"
mkdir -p "$dir/bin"
indir() { # url sha hedef
  curl -fsSL --retry 3 -o "$3" "$1"
  echo "$2  $3" | shasum -a 256 -c -
}
indir "https://github.com/yonaskolb/XcodeGen/releases/download/$XCODEGEN_SURUM/xcodegen.zip" "$XCODEGEN_SHA" "$dir/xcodegen.zip"
indir "https://github.com/cpisciotta/xcbeautify/releases/download/$XCBEAUTIFY_SURUM/xcbeautify-$XCBEAUTIFY_SURUM-universal-apple-macosx.zip" "$XCBEAUTIFY_SHA" "$dir/xcbeautify.zip"
unzip -qo "$dir/xcodegen.zip" -d "$dir"
unzip -qjo "$dir/xcbeautify.zip" release/xcbeautify -d "$dir/bin"
chmod +x "$dir/xcodegen/bin/xcodegen" "$dir/bin/xcbeautify"
echo "$dir/xcodegen/bin" >> "${GITHUB_PATH:?}"
echo "$dir/bin" >> "$GITHUB_PATH"
"$dir/xcodegen/bin/xcodegen" --version
"$dir/bin/xcbeautify" --version
