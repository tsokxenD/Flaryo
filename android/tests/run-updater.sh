#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"; kit="$(realpath "$1")"; t="$(mktemp -d)";trap 'rm -rf "$t"' EXIT
cd "$root/android/src/app/emberlane/proxy"
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$kit/android-35/android.jar" -d "$t" ReleasePolicy.java MoatWire.java ProbeStage.java UpdateIntegrity.java DownloadWire.java "$root/tests/UpdateSecurityTest.java" "$root/tests/UpdateSocketTest.java"
if [[ "${2:-}" == "--live" ]];then
  java -cp "$t:$kit/android-35/android.jar" app.emberlane.proxy.UpdateSecurityTest "$t/test.apk"
else java -cp "$t:$kit/android-35/android.jar" app.emberlane.proxy.UpdateSecurityTest;fi

keytool -genkeypair -alias fixture -keyalg EC -groupname secp256r1 -storetype PKCS12 -keystore "$t/fixture.p12" -storepass fixture-only -keypass fixture-only -dname "CN=Flaryo local test fixture" -ext "SAN=DNS:github.com,DNS:release-assets.githubusercontent.com" -validity 1 >/dev/null 2>&1
java -cp "$t:$kit/android-35/android.jar" app.emberlane.proxy.UpdateSocketTest "$t/fixture.p12"
