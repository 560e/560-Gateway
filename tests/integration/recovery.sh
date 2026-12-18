#!/bin/bash
# Uses private mounts, fabricated account records and a systemctl stand-in.
set -euo pipefail
if [ "${1:-}" != namespace ]; then
 export LAB=$(mktemp -d)
 go build -trimpath -o "$LAB/console-test" ./tests/integration/console
 dpkg-deb -x dist/560-gateway_1.0.0~alpha23_amd64.deb "$LAB"
 exec unshare --mount --net --propagation private bash "$0" namespace
fi
for x in net mnt;do [ "$(readlink /proc/self/ns/$x)" != "$(readlink /proc/1/ns/$x)" ] || exit 1;done
cd "$LAB"
ip link set lo up
ip link add gwtest type dummy
ip addr add 192.168.18.2/24 dev gwtest
ip link set gwtest up
echo 0 > /proc/sys/net/ipv4/conf/gwtest/forwarding
mount -t tmpfs tmpfs /run
mount -t tmpfs tmpfs /var/lib
mkdir -p /run/560-gateway /var/lib/560-gateway/{agent,profile}
printf 'gw560:x:45671:45671::/:/bin/false\n' > passwd
printf 'gw560:x:45671:\ngw560-proxy:x:45672:\n' > group
mount --bind passwd /etc/passwd
mount --bind group /etc/group
cat > systemctl <<'EOF'
#!/bin/sh
echo "$@" >> /run/actions
[ "$1" = stop ]
EOF
chmod +x systemctl
export PATH="$LAB:$LAB/usr/bin:$LAB/usr/lib/560-gateway:$PATH"
[ "$(command -v systemctl)" = "$LAB/systemctl" ]
trap 'for pid in $(jobs -pr); do kill "$pid" || true; done' EXIT
gateway-recovery &
watch=$!
gateway-agent &
sleep .5
test -S /run/560-gateway/control.sock
test -f /run/560-gateway/recovery
if setpriv --reuid=45673 --regid=45673 --clear-groups 560-gateway status 2>/dev/null;then exit 1;fi
makeplan(){
 echo "$1" | 560-gateway plan > plan.json
 id=$(sed -n 's/.*"id": "\([^"]*\)".*/\1/p' plan.json)
 hash=$(sed -n 's/.*"digest": "\([^"]*\)".*/\1/p' plan.json)
 test -n "$id" && test -n "$hash"
 data="{\"ID\":\"$id\",\"Digest\":\"$hash\",\"expected_revision\":0}"
}
makeplan '{"Settings":{"Kind":"proxy","Enabled":true,"Mode":"rule","Port":17890,"YAML":"proxies: []"}}'
if echo "$data" | 560-gateway apply;then exit 1;fi
560-gateway status | grep rolled_back
makeplan '{"Settings":{"Kind":"proxy","Enabled":false}}'
if echo "$data" | sed "s/$hash/invalid/" | 560-gateway apply;then exit 1;fi
echo "$data" | 560-gateway apply | grep awaiting_confirm
kill "$watch";wait "$watch" || true
gateway-recovery &
sleep .5
560-gateway status | grep rolled_back
makeplan '{"Settings":{"Kind":"proxy","Enabled":false}}'
echo "$data" | 560-gateway apply | grep awaiting_confirm
echo "$data" | 560-gateway confirm | grep committed
if echo "$data" | 560-gateway confirm;then exit 1;fi
echo "service double: rejected bad digest, recovered after failed restart and watchdog reboot, rejected replay"

chmod 755 "$LAB"
install -d -m 700 -o 45671 -g 45671 /var/lib/560-gateway/web
setpriv --reuid=45671 --regid=45671 --clear-groups --no-new-privs 560-gateway serve -listen 127.0.0.1:46080 &
for n in {1..60};do [ ! -e /var/lib/560-gateway/web/setup.token ] || break;sleep .1;done
sleep .2
prior=$(cat /proc/sys/net/ipv4/conf/gwtest/forwarding)
GW560_ISOLATED=1 ./console-test
[ "$(cat /proc/sys/net/ipv4/conf/gwtest/forwarding)" = "$prior" ]
if nft list tables|grep -q gateway560;then exit 1;fi
