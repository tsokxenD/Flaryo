#!/usr/bin/env bash
# Test the previous official source release, not a rewritten selection algorithm.
set -euo pipefail
base="$(realpath "$1")";kit="$(realpath "$2")";json="$(realpath "$3")";script="$(dirname "$(realpath "$0")")";d="$(mktemp -d)";trap 'rm -rf "$d"' EXIT
cd "$base/android";tools="$kit/android-15";sdk="$kit/android-35/android.jar";tor="$kit/tor-deps"
"$tools/aapt2" compile --dir res -o "$d/rs.zip";"$tools/aapt2" link -I "$sdk" --custom-package app.emberlane.proxy --manifest AndroidManifest.xml --java "$d/gen" -o "$d/test-res.apk" "$d/rs.zip"
libs="$json:$sdk:$kit/hev/classes.jar:$tor/tor/classes.jar:$tor/ipt/classes.jar:$tor/broadcast/classes.jar:$tor/kotlin.jar:$kit/annotation.jar:$kit/jspecify.jar"
mapfile -t all < <(find src "$d/gen" -name '*.java')
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$libs" -d "$d/classes" "${all[@]}" "$script/UpdateEntryTest.java"
java -cp "$d/classes:$libs" app.emberlane.proxy.UpdateEntryTest
