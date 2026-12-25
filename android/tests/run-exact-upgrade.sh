#!/usr/bin/env bash
set -euo pipefail
oldsrc="$(realpath "$1")";oldapk="$(realpath "$2")";apk="$(realpath "$3")";kit="$(realpath "$4")";json="$(realpath "$5")";testfile="$(cd "$(dirname "$0")" && pwd)/ExactUpgradeTest.java";t="$(mktemp -d)";trap 'rm -rf "$t"' EXIT
cd "$oldsrc/android";sdk="$kit/android-35/android.jar";tor="$kit/tor-deps";apksig="$kit/android-15/lib/apksigner.jar"
"$kit/android-15/aapt2" compile --dir res -o "$t/resources.zip"
"$kit/android-15/aapt2" link -I "$sdk" --custom-package app.emberlane.proxy --manifest AndroidManifest.xml --java "$t/gen" -o "$t/test-res.apk" "$t/resources.zip"
libs="$json:$sdk:$kit/hev/classes.jar:$tor/tor/classes.jar:$tor/ipt/classes.jar:$tor/broadcast/classes.jar:$tor/kotlin.jar:$kit/annotation.jar:$kit/jspecify.jar:$apksig"
mapfile -t all < <(find src "$t/gen" -name '*.java')
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$libs" -d "$t/classes" "${all[@]}" "$testfile"
identity(){ "$kit/android-15/aapt2" dump badging "$1" | sed -n "s/^package: name='\([^']*\)' versionCode='\([^']*\)' versionName='\([^']*\)'.*/\1 \3 \2/p"; }
read -r oldPackage oldVer oldCode < <(identity "$oldapk")
read -r newPackage newVer newCode < <(identity "$apk")
java -cp "$t/classes:$libs" app.emberlane.proxy.ExactUpgradeTest "$oldapk" "$apk" "$oldPackage" "$oldVer" "$oldCode" "$newPackage" "$newVer" "$newCode"
