#!/bin/bash
# No real account or external networking. Simulate only Tailscale's CLI boundary.
set -euo pipefail
if [[ ${1:-} != namespace ]]; then
  export LAB=$(mktemp -d)
  go test -trimpath -c -o "$LAB/check" ./internal/core
  exec unshare --mount --net --propagation private bash "$0" namespace
fi
for ns in net mnt; do
  test "$(readlink /proc/self/ns/$ns)" != "$(readlink /proc/1/ns/$ns)"
done
mount -t tmpfs tmpfs /etc
mount -t tmpfs tmpfs /run
mount -t tmpfs tmpfs /var/lib
mkdir -p /var/lib/560-gateway/agent
mkdir /etc/560-gateway /run/560-gateway
touch /etc/560-gateway/manage-mesh
cat >"$LAB/tailscale" <<'EOF'
#!/bin/bash
echo "$*" >>/run/ts-args
if [[ $* == *failed.example* ]];then exit 1;fi
echo '{"AuthURL":"https://example.org/login"}'
EOF
chmod +x "$LAB/tailscale"
PATH="$LAB" GW560_STANDALONE_TEST=yes "$LAB/check" -test.run '^TestStandaloneMesh$' -test.v
grep -qx 'up --json --timeout=12s --accept-routes=false --accept-dns=false' /run/ts-args
test "$(wc -l </run/ts-args)" = 4
test "$(grep -c -- '--login-server=https://mesh.example' /run/ts-args)" = 2
