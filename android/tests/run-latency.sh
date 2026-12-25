#!/usr/bin/env bash
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"; kit="$(realpath "$1")"; json="$(realpath "$2")"
# org.json:json:20240303, test runtime only; Android uses its platform JSON.
echo "3cf6cd6892e32e2b4c1c39e0f52f5248a2f5b37646fdfbb79a66b46b618414ed  $json" | sha256sum --check --status
t="$(mktemp -d)";trap 'rm -rf "$t"' EXIT
keytool -genkeypair -alias fixture -keyalg EC -groupname secp256r1 -storetype PKCS12 -keystore "$t/fixture.p12" -storepass fixture-only -keypass fixture-only -dname "CN=Flaryo local test fixture" -ext "SAN=DNS:check.torproject.org" -validity 1 >/dev/null 2>&1
cd "$root/android/src/app/emberlane/proxy"
java -jar "$kit/ecj.jar" -nowarn -source 1.8 -target 1.8 -cp "$json" -d "$t" ProbeStage.java MoatWire.java TorRouteTelemetry.java Regions.java "$root/tests/LatencyParityTest.java"
java -cp "$t:$json" app.emberlane.proxy.LatencyParityTest "$t/fixture.p12"
