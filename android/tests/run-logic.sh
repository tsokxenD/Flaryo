#!/usr/bin/env bash
set -eu
root="$(cd "$(dirname "$0")/.." && pwd)"; kit="$(realpath "$1")"; t="$(mktemp -d)"; trap 'rm -rf "$t"' EXIT
cd "$root/android/src/app/emberlane/proxy"
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -d "$t" ReleasePolicy.java ActiveSession.java ConnectProgress.java ProbeStage.java Regions.java RouteApply.java Samples.java VpnConsent.java "$root/tests/LogicTest.java"
java -cp "$t" app.emberlane.proxy.LogicTest


java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$kit/android-35/android.jar" -d "$t" ProbeStage.java MoatWire.java "$root/tests/SocksProtocolTest.java"
java -cp "$t:$kit/android-35/android.jar" app.emberlane.proxy.SocksProtocolTest

java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -d "$t" ReleasePolicy.java "$root/tests/ReleasePolicyTest.java"
java -cp "$t" app.emberlane.proxy.ReleasePolicyTest
