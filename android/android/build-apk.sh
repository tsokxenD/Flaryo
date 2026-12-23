#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")"
dir="$PWD"; root="$(cd .. && pwd)"
kit="${1:-${ANDROID_KIT:-}}"; : "${kit:?Pass path to Emberlane Android kit}"
kit="$(realpath "$kit")"
tools="$(dirname "$(find "$kit" -name aapt2 -type f -print -quit)")"
platform="$(find "$kit" -name android.jar -type f -print -quit)"
: "${platform:?Missing Android SDK Platform 35}"
mkdir -p "$dir/out" "$root/dist"
stage="$(mktemp -d "$dir/out/stage-XXXX")"; trap 'rm -rf "$stage"' EXIT
mkdir -p "$stage/assets/web" "$stage/java" "$stage/dex" "$stage/classes" "$stage/lib" "$stage/assets/licenses"
if [[ -n "${WEB_SOURCE:-}" ]];then web="$WEB_SOURCE";else web="$root/web";fi
test -s "$web/index.html"
cp -a "$web/." "$stage/assets/web/"
mkdir -p "$stage/assets/transport"
install -m 644 res-public/webtunnel-defaults.txt "$stage/assets/transport/bridges.txt"
# The canonical owner/repo is public; never bake access tokens into a release.
mkdir -p "$stage/assets/config"
install -m 644 res-public/repository.txt "$stage/assets/config/repository.txt"
tor="$kit/tor-deps"
abis="${EMBERLANE_ABIS:-arm64-v8a}"
for abi in $abis;do
  case "$abi" in arm64-v8a|armeabi-v7a|x86_64) ;; *) printf 'Unsupported ABI: %s\n' "$abi" >&2; exit 2;; esac
  mkdir -p "$stage/lib/$abi"
  cp "$kit/hev/jni/$abi/libhev-socks5-tunnel.so" "$tor/tor/jni/$abi/libtor.so" "$tor/ipt/jni/$abi/libgojni.so" "$stage/lib/$abi/"
done
mkdir -p "$stage/assets/tor"
cp "$tor/tor/res/raw/geoip" "$tor/tor/res/raw/geoip6" "$stage/assets/tor/"
cp "$tor/TOR-LICENSE" "$tor/IPT-LICENSE" "$stage/assets/licenses/"
cp "$kit/HEV-LICENSE" "$stage/assets/licenses/hev-MIT.txt"
if [[ -d "$root/licenses" ]]; then cp -a "$root/licenses/." "$stage/assets/licenses/"; fi
manifest="$dir/AndroidManifest.xml"
"$tools/aapt2" compile --dir res -o "$stage/resources.zip"
"$tools/aapt2" link -I "$platform" --custom-package app.emberlane.proxy --manifest "$manifest" --java "$stage/java" -A "$stage/assets" -o "$stage/base.apk" "$stage/resources.zip"
libs=("$kit/hev/classes.jar" "$tor/tor/classes.jar" "$tor/ipt/classes.jar" "$tor/broadcast/classes.jar" "$tor/kotlin.jar")
classpath=$(IFS=:;echo "${libs[*]}")
mapfile -t sources < <(find src "$stage/java" -type f -name '*.java' -print)
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 \
    -bootclasspath "$platform:$tools/core-lambda-stubs.jar" \
    -classpath "$classpath:$kit/annotation.jar:$kit/jspecify.jar" -d "$stage/classes" "${sources[@]}"
mapfile -t classes < <(find "$stage/classes" -type f -name '*.class' -print)
java -cp "$kit/r8-stable.jar" com.android.tools.r8.D8 --release --min-api 28 --lib "$platform" --output "$stage/dex" "${classes[@]}" "${libs[@]}"
cp "$stage/base.apk" "$stage/unaligned.apk"
(cd "$stage/dex" && zip -q -0 "$stage/unaligned.apk" classes*.dex)
(cd "$stage" && zip -q -6 -r "$stage/unaligned.apk" lib)
"$tools/zipalign" -P 16 -f 4 "$stage/unaligned.apk" "$stage/aligned.apk"
version="$(sed -n 's/.*android:versionName="\([^"]*\)".*/\1/p' "$manifest")"
out="$root/dist/Emberlane-${version}-Android.apk"
if [[ -z "${EMBERLANE_KEYSTORE:-}" ]]; then
  out="$root/dist/Emberlane-${version}-Android-UNSIGNED.apk"
  mv "$stage/aligned.apk" "$out"
else
  : "${EMBERLANE_PASSWORD:?Set signing password outside repository}"
  : "${EMBERLANE_ALIAS:?Set signing alias outside repository}"
  test -r "$EMBERLANE_KEYSTORE"
  "$tools/apksigner" sign --v4-signing-enabled false --ks "$EMBERLANE_KEYSTORE" --ks-pass env:EMBERLANE_PASSWORD --key-pass env:EMBERLANE_PASSWORD --ks-key-alias "$EMBERLANE_ALIAS" --out "$stage/signed.apk" "$stage/aligned.apk"
  "$tools/apksigner" verify -v "$stage/signed.apk"
  mv "$stage/signed.apk" "$out"
fi
"$tools/zipalign" -c -P 16 4 "$out"
"$tools/aapt2" dump badging "$out" | grep -E '^(package|application-label|native-code)'
unzip -p "$out" assets/web/index.html | cmp - "$web/index.html"
echo "Saved $out"
