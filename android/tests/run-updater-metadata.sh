#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"; kit="$(realpath "$1")"; json="$(realpath "$2")"; original="$(realpath "$3")"
t="$(mktemp -d)";trap 'rm -rf "$t"' EXIT
cd "$root/android";sdk="$kit/android-35/android.jar";tor="$kit/tor-deps"
"$kit/android-15/aapt2" compile --dir res -o "$t/resources.zip"
"$kit/android-15/aapt2" link -I "$sdk" --custom-package app.emberlane.proxy --manifest AndroidManifest.xml --java "$t/gen" -o "$t/test-res.apk" "$t/resources.zip"
libs="$json:$sdk:$kit/hev/classes.jar:$tor/tor/classes.jar:$tor/ipt/classes.jar:$tor/broadcast/classes.jar:$tor/kotlin.jar:$kit/annotation.jar:$kit/jspecify.jar"
mapfile -t all < <(find src "$t/gen" -name '*.java')
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$libs" -d "$t/classes" "${all[@]}" "$root/tests/UpdateMetadataTest.java"
java -cp "$t/classes:$libs" app.emberlane.proxy.UpdateMetadataTest
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -d "$t/old" "$original" "$root/tests/OldSuffixTest.java"
java -cp "$t/old" app.emberlane.proxy.OldSuffixTest
