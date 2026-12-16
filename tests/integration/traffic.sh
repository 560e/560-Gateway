#!/bin/bash
set -euo pipefail
if [ "${1:-}" != namespace ]; then
 export LAB=$(mktemp -d)
 go build -trimpath -o "$LAB/traffic" ./tests/integration/traffic
 go test -trimpath -c -o "$LAB/live" ./internal/core
 exec unshare --mount --net --propagation private bash "$0" namespace
fi
for x in net mnt; do [ "$(readlink /proc/self/ns/$x)" != "$(readlink /proc/1/ns/$x)" ] || exit 1; done
cd "$LAB"
mount -t tmpfs tmpfs /run
export GW560_ISOLATED=1
echo 0 > /proc/sys/net/ipv4/ip_forward
ip link set lo up
ip netns add client
ip netns add origin
trap 'for pid in $(jobs -pr); do kill "$pid" || true; done' EXIT
ip link add gwtest type veth peer name origin0 netns origin
ip -n origin link add swport type veth peer name client0 netns client
ip -n origin link add lanbr type bridge
ip -n origin link set swport master lanbr
ip -n origin link set origin0 master lanbr
ip -n origin link set swport up
ip -n origin link set lanbr up
ip -n origin link set lo up
ip -n origin addr add 192.168.18.1/24 dev lanbr
ip addr add 192.168.18.2/24 dev gwtest
ip link set gwtest up
ip route add default via 192.168.18.1
ip -n client addr add 192.168.18.7/24 dev client0
ip -n client link set client0 up
ip -n client route add 198.51.100.8/32 via 192.168.18.2
ip -n origin addr add 198.51.100.8/32 dev lo
ip -n origin addr add 1.1.1.1/32 dev lo
ip -n origin link set origin0 up
ip netns exec origin ./traffic origin > origin.log &
./traffic render > policy.nft
nft -c -f policy.nft
mkdir lan
export LAB_PASS=$(cat /proc/sys/kernel/random/uuid)
./traffic lan > lan/config.yaml
mihomo -t -d "$LAB/lan"
mihomo -d "$LAB/lan" > mihomo.log 2>&1 &
sleep 2
ip netns exec client ./traffic mixed anonymous
ip netns exec client ./traffic mixed success
ip netns exec client ./traffic client denied
ip rule add priority 1560 fwmark 1/1 table 10560
ip route add local 0.0.0.0/0 dev lo table 10560
nft -f policy.nft
ip netns exec client ./traffic client success
ip -n client addr del 192.168.18.7/24 dev client0
ip -n client addr add 192.168.18.9/24 dev client0
ip -n client route replace 198.51.100.8/32 via 192.168.18.2
ip netns exec client ./traffic client denied
ip netns exec client ./traffic mixed denied
ss -H -lnut "sport = :7893" | grep 127.0.0.1
nft delete table inet gateway560
ip rule del priority 1560 fwmark 1/1 table 10560
ip route del local 0.0.0.0/0 dev lo table 10560
ip -n client addr del 192.168.18.9/24 dev client0
ip -n client addr add 192.168.18.7/24 dev client0
ip -n client route replace 198.51.100.8/32 via 192.168.18.2
./traffic render block > block.nft
./traffic render direct > direct.nft
nft -c -f block.nft
nft -c -f direct.nft
nft -f block.nft
echo 1 > /proc/sys/net/ipv4/ip_forward
echo 0 > /proc/sys/net/ipv4/conf/all/send_redirects
echo 0 > /proc/sys/net/ipv4/conf/gwtest/send_redirects
ip netns exec client ./traffic client denied
nft delete table inet gateway560
nft -f direct.nft
ip netns exec client ./traffic client success
cat origin.log
test "$(grep -c 'source 192.168.18.2:' origin.log)" -ge 4
if grep -q 'source 192.168.18.7:' origin.log;then exit 1;fi
nft delete table inet gateway560

if command -v dnsmasq >/dev/null;then
 mount -t tmpfs tmpfs /var/lib
 mkdir -p /var/lib/560-gateway/agent
 echo 0 > /proc/sys/net/ipv4/conf/gwtest/forwarding
 ss -lnut | grep 11053
 ip netns exec origin dnsmasq --keep-in-foreground --pid-file= --conf-file=/dev/null --user=root --no-resolv --no-hosts --address=/outside.example/1.1.1.1 --address=/origin.test/198.51.100.8 --address=/origin.tail.test/198.51.100.8 --ptr-record=1.18.168.192.in-addr.arpa,origin.test &
 GW_LIVE=yes ./live -test.run '^Test(Live|WholeLANSave|VLESSMihomo)$' -test.v
fi
