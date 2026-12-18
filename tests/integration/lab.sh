#!/bin/bash
set -eu
if [ "${1:-}" != namespace ]; then
  sandbox=$(mktemp -d)
  export LAB="$sandbox/internal/core"
  mkdir -p "$LAB" "$sandbox/docs"
  cp docs/ai-proxy-sites.txt "$sandbox/docs/"
  go test -trimpath -c -o "$LAB/check" ./internal/core
  exec unshare -n bash "$0" namespace
fi
[ "$(readlink /proc/self/ns/net)" != "$(readlink /proc/1/ns/net)" ] || exit 1
ip link set lo up
GW_DNS_LAB=1 GW_TEST_MIHOMO="$(command -v mihomo)" "$LAB/check" -test.run '^TestSmartDNS(Lab|Profile)$' -test.v
ip link add gwtest type dummy
ip addr add 192.168.18.2/24 dev gwtest
ip link set gwtest up
export GW560_ISOLATED=1 TS_NO_LOGS_NO_SUPPORT=true
cd "$LAB"
tailscaled --tun=userspace-networking --state=mem: --socket="$LAB/ts.sock" --statedir="$LAB" > daemon.log 2>&1 &
pid=$!
trap 'kill "$pid" 2>/dev/null || true' EXIT
for i in {1..50}; do [ ! -S ts.sock ] || break; sleep .1; done
tailscale --socket="$LAB/ts.sock" status --json > status.json || true
grep -E '"BackendState": "NeedsLogin"' status.json
tailscale --socket="$LAB/ts.sock" debug prefs | grep -E '"(CorpDNS|RouteAll)"'
./check -test.v
