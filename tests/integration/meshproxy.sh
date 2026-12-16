#!/bin/bash
set -euo pipefail
if [ "${1:-build}" = build ];then
 export LAB=$(mktemp -d)
 go test -trimpath -c -o "$LAB/check" ./internal/core
 exec unshare --mount --net --propagation private bash "$0" namespace
fi
[ "$1" = namespace ]
for ns in net mnt;do [ "$(readlink /proc/self/ns/$ns)" != "$(readlink /proc/1/ns/$ns)" ]||exit 1;done
cd "$LAB"
mount -t tmpfs tmpfs /run
mount -t tmpfs tmpfs /var/lib
mkdir -p /var/lib/560-gateway/agent
ip link set lo up
for peer in client origin;do
 ip netns add "$peer"
 ip -n "$peer" link set lo up
 iface=tailscale0
 if [ "$peer" = origin ];then iface=labwan;fi
 ip link add "$iface" type veth peer name eth0 netns "$peer"
 ip link set "$iface" up
 ip -n "$peer" link set eth0 up
done
ip addr add 100.90.42.8/24 dev tailscale0
ip addr add fd7a:115c:a1e0::8/64 dev tailscale0 nodad
ip -n client addr add 100.90.42.6/24 dev eth0
ip -n client addr add 100.90.42.7/24 dev eth0
ip -n client addr add fd7a:115c:a1e0::5/64 dev eth0 nodad
ip -n client route add default via 100.90.42.8
ip -n client -6 route add default via fd7a:115c:a1e0::8
ip netns add desktop
ip -n origin link add lanbr type bridge
ip -n origin link add lanport type veth peer name eth0 netns desktop
for dev in eth0 lanport; do ip -n origin link set "$dev" master lanbr;ip -n origin link set "$dev" up;done
ip -n origin link set lanbr up
ip -n desktop link set lo up
ip -n desktop link set eth0 up
ip -n desktop addr add 192.168.50.7/24 dev eth0
ip -n desktop route add default via 192.168.50.1
ip addr add 192.168.50.1/24 dev labwan
ip addr add 2001:db8:1::1/64 dev labwan nodad
ip -n origin addr add 192.168.50.2/24 dev lanbr
ip -n origin addr add 2001:db8:1::2/64 dev lanbr nodad
ip -n origin route add default via 192.168.50.1
ip -n origin -6 route add default via 2001:db8:1::1
ip route add default via 192.168.50.2
ip -6 route add default via 2001:db8:1::2
for ip in 183.240.99.224 203.0.113.17 223.5.5.5;do ip -n origin addr add "$ip"/32 dev lo;done
ip -n origin addr add 2001:db8:2::9/128 dev lo nodad
echo 1 >/proc/sys/net/ipv4/ip_forward
echo 1 >/proc/sys/net/ipv6/conf/all/forwarding
trap 'for pid in $(jobs -pr);do kill "$pid" || true;done' EXIT
export GW_LINK_LAB=yes
ip netns exec origin ./check -test.run '^TestLinkOrigin$' &
./check -test.run '^TestLinkLab$' -test.v
