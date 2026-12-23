#!/usr/bin/env bash
set -euo pipefail
: "${1:?Specify a directory for build dependencies}"
mkdir -p "$1";cd "$1"
get(){ curl -fLsS --retry 1 --max-time 180 "$1" -o "$2"; }
base=https://dl.google.com/android/repository
gm=https://dl.google.com/dl/android/maven2
m=https://repo.maven.apache.org/maven2
v=https://github.com/heiher/hev-socks5-tunnel
get "$base/platform-35_r02.zip" platform.zip
get "$base/build-tools_r35_linux.zip" tools.zip
get "$m/org/eclipse/jdt/ecj/3.39.0/ecj-3.39.0.jar" ecj.jar
get "$gm/androidx/annotation/annotation-jvm/1.8.1/annotation-jvm-1.8.1.jar" annotation.jar
get "$m/org/jspecify/jspecify/1.0.0/jspecify-1.0.0.jar" jspecify.jar
get "$v/releases/download/2.21.0/hev-socks5-tunnel.aar" hev.aar
get https://raw.githubusercontent.com/heiher/hev-socks5-tunnel/2.21.0/LICENSE HEV-LICENSE
printf '%s\n' '1bbdf035cf1185bcff63a3c8396b4949cff8cf385023d3f4d16dff786902ad34  hev.aar' | sha256sum -c
unzip -qo platform.zip
unzip -qo tools.zip
unzip -qo hev.aar -d hev


mkdir -p tor-deps
cd tor-deps
get "$m/info/guardianproject/tor-android/0.4.9.18.1/tor-android-0.4.9.18.1.aar" tor.aar
get "$m/com/netzarchitekten/IPtProxy/5.10.0/IPtProxy-5.10.0.aar" ipt.aar
get "$gm/androidx/localbroadcastmanager/localbroadcastmanager/1.1.0/localbroadcastmanager-1.1.0.aar" broadcast.aar
get "$m/org/jetbrains/kotlin/kotlin-stdlib/2.2.10/kotlin-stdlib-2.2.10.jar" kotlin.jar
get https://raw.githubusercontent.com/guardianproject/tor-android/master/LICENSE TOR-LICENSE
get https://raw.githubusercontent.com/tladesignz/IPtProxy/master/LICENSE IPT-LICENSE
printf '%s\n' '85083f2e4dcffdda46849b10cda81cbfaf7e484fb0fad3c23b91ee5f7c9ab061  tor.aar' \
 'b93f7af359b0d6cf01ecd469cc3db52562ee147afbb3a4e93ad15ee122126631  ipt.aar' \
 'a22b94a77789f3b34becd24082231300524011ccc83f026142c49ad60131379b  broadcast.aar' \
 '9c67cc79efd6b9215b49d2a4308f5f3433537376c7c88e89bdd6729bd096e61a  kotlin.jar' | sha256sum -c
unzip -qo tor.aar -d tor
unzip -qo ipt.aar -d ipt
unzip -qo broadcast.aar classes.jar -d broadcast
cd ..
get "$gm/com/android/tools/r8/9.6.3/r8-9.6.3.jar" r8-stable.jar
printf '%s\n' '1b6a1ae2e088c7821256c71e1e5df7b0d0b1e4ed397bede779bfe116754895ac  r8-stable.jar' | sha256sum -c
