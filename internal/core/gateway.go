package core

import (
	"errors"
	"fmt"
	"net/netip"
	"strings"
)

// The router remains the upstream. Only the clients' DHCP router option
// should point to the LAN address of this machine.
func checkGateway(s Settings) error {
	if !s.Gateway {
		return nil
	}
	p, e := netip.ParsePrefix(s.CIDR)
	if e != nil || !p.Addr().Is4() || !p.Addr().IsPrivate() || p.Bits() < 16 || p.Bits() > 30 || p != p.Masked() {
		return errors.New("全网接管仅允许本机直连的 /16 至 /30 私网")
	}
	if !s.IPv4 || !s.NAT || !validDevices(s) || s.Failure != "block" && s.Failure != "direct" {
		return errors.New("请确认 IPv4 范围、同接口 NAT 和代理故障行为")
	}
	for _, raw := range []string{s.LAN, s.Router} {
		a, e := netip.ParseAddr(raw)
		if e != nil || !p.Contains(a) || a == p.Addr() || !p.Contains(a.Next()) {
			return Invalid
		}
	}
	if localIP(netip.MustParseAddr(s.Router)) {
		return errors.New("上级路由必须是另一台设备")
	}
	rows, e := ipJSON("route", "show", "default", "table", "main")
	if e != nil || len(rows) != 1 || rows[0].Dev != s.Interface || rows[0].Gateway != s.Router {
		return errors.New("上级路由必须与本机唯一的 IPv4 默认路由及网卡一致，请勿将两个网关互指")
	}
	return nil
}

func (l Lease) gatewayRules(s Settings, nets []netip.Prefix, healthy bool) (string, error) {
	if err := checkGateway(s); err != nil {
		return "", err
	}
	network := netip.MustParsePrefix(s.CIDR)
	broadcast := network.Addr().As4()
	for bit := network.Bits(); bit < 32; bit++ {
		broadcast[bit/8] |= byte(128 >> (bit % 8))
	}
	skip := []string{s.Router, s.LAN, network.Addr().String(), netip.AddrFrom4(broadcast).String()}
	var direct, mesh, off, block, pass, denyDNS []string
	for _, d := range s.Clients {
		if localIP(netip.MustParseAddr(d.IP)) || d.IP == s.Router {
			return "", Invalid
		}
		if !d.DNS || d.Policy == "off" || d.Policy == "deny" {
			denyDNS = append(denyDNS, d.IP)
		}
		switch d.Policy {
		case "off", "deny":
			off = append(off, d.IP)
		case "direct":
			direct = append(direct, d.IP)
		case "mesh":
			mesh = append(mesh, d.IP)
		case "proxy":
			if d.Failure == "direct" {
				pass = append(pass, d.IP)
			} else {
				block = append(block, d.IP)
			}
		default:
			return "", Invalid
		}
	}
	private := []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/3"}
	for _, p := range nets {
		if p.Addr().Is4() && p.Bits() > 0 {
			private = append(private, p.String())
		}
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	bySource := func(ips []string, action string) {
		if len(ips) > 0 {
			line(" ip saddr { %s } %s", strings.Join(ips, ", "), action)
		}
	}
	line("table inet gateway560 {")
	line(" comment \"gw560-%s\"", l.Owner)
	line(" set protected { type ipv4_addr; flags interval; auto-merge; elements = { %s } }", strings.Join(private, ", "))
	b.WriteString(meterRules(s.Interface, s.CIDR, "@protected", 4))
	line(" set reserved { type ipv4_addr; elements = { %s } }", strings.Join(skip, ", "))
	line(" counter diverted { }")
	line(" counter forwarded { }")
	line(" counter denied { }")
	remote := meshForwardSet(s.CIDR)
	if remote != "" {
		line(" set mesh_targets { type ipv4_addr; flags interval; auto-merge; elements = { %s } }", remote)
		line(" counter to_mesh { }")
	}
	if s.IPv6 {
		v6, err := l.ipv6Rules(s, healthy)
		if err != nil {
			return "", err
		}
		b.WriteString(v6)
	}
	b.WriteString(s.smartDNSRules(lanDNS6(s)))
	line(" chain pre { type filter hook prerouting priority mangle; policy accept;")
	line(" iifname != %q return", s.Interface)
	line(" ip saddr != %s return", s.CIDR)
	line(" ip saddr @reserved return")
	line(" ct direction reply return")
	line(" fib daddr type local return")
	line(" ip daddr @protected return")
	bySource(off, "return")
	bySource(direct, "return")
	bySource(mesh, "return")
	line(" meta l4proto { tcp, udp } th dport 53 return")
	if healthy && s.WorkMode == "tun" {
		line(" meta nfproto ipv4 meta mark 0 meta l4proto { tcp, udp } meta mark set meta mark | %#x counter name diverted accept", l.R.Mark)
	} else if healthy {
		line(" meta mark 0 meta l4proto { tcp, udp } tproxy ip to 127.0.0.1:%d meta mark set meta mark | %#x counter name diverted accept", s.transparentPort(), l.R.Mark)
	}
	line(" }")
	// Enforce fail-closed in forward too, including the short interval while
	// Mihomo restarts and TPROXY cannot find a listening socket.
	line(" chain transit { type filter hook forward priority -5; policy accept;")
	if s.WorkMode == "tun" {
		line(" iifname %q oifname %q ip daddr %s ct direction reply ct state established,related return", tunName, s.Interface, s.CIDR)
		line(" iifname %q drop", tunName)
	}
	line(" iifname != %q return", s.Interface)
	line(" meta nfproto != ipv4 return")
	line(" ct direction reply ct state established,related return")
	line(" ip saddr != %s drop", s.CIDR)
	line(" ip saddr @reserved drop")
	bySource(off, "counter name denied drop")
	if remote != "" {
		line(" oifname \"tailscale0\" ip daddr @mesh_targets counter name to_mesh return")
	}
	bySource(mesh, "drop")
	if healthy && s.WorkMode == "tun" {
		line(" oifname %q meta mark & %#x != 0 return", tunName, l.R.Mark)
	}
	line(" oifname != %q drop", s.Interface)
	line(" ip daddr @protected return")
	line(" meta l4proto { tcp, udp } th dport 53 return")
	bySource(block, "meta l4proto { tcp, udp } counter name denied drop")
	bySource(direct, "counter name forwarded return")
	bySource(pass, "counter name forwarded return")
	if s.Failure == "block" {
		line(" meta l4proto { tcp, udp } counter name denied drop")
	}
	line(" counter name forwarded return")
	line(" }")
	line(" chain post { type nat hook postrouting priority srcnat; policy accept;")
	if remote != "" {
		line(" iifname %q oifname \"tailscale0\" ip saddr %s ip daddr @mesh_targets ct direction original masquerade", s.Interface, s.CIDR)
	}
	line(" iifname %q oifname %q ip saddr %s ip saddr != @reserved ip daddr != @protected snat ip to %s", s.Interface, s.Interface, s.CIDR, s.LAN)
	line(" }")
	line(" chain redirects { type filter hook output priority filter; policy accept;")
	line(" oifname %q ip daddr %s icmp type redirect drop", s.Interface, s.CIDR)
	line(" }")
	line(" chain guard { type filter hook input priority filter; policy accept;")
	if s.WorkMode == "tun" {
		line(" iifname %q drop", tunName)
	}
	line(" iifname != \"lo\" fib daddr type local meta l4proto { tcp, udp } th dport %d drop", s.transparentPort())
	if s.DNS {
		line(" meta nfproto != ipv4 return")
		line(" ip daddr != %s return", s.LAN)
		line(" meta l4proto != { tcp, udp } return")
		line(" th dport != 53 return")
		line(" iifname \"lo\" return")
		bySource(denyDNS, "drop")
		line(" iifname %q ip saddr %s ip saddr != @reserved return", s.Interface, s.CIDR)
		line(" drop")
	}
	line(" }")
	line("}")
	return b.String(), nil
}

// Only redirect ordinary DNS already routed through this gateway. Leave local
// resolvers, management networks, router traffic and device overrides alone.
func (s Settings) smartDNSRules(v6 string) string {
	if !s.Gateway || !s.DNS || !s.SmartDNS {
		return ""
	}
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }
	line(" chain smart_dns { type nat hook prerouting priority dstnat; policy accept;")
	line(" iifname != %q return", s.Interface)
	line(" meta l4proto != { tcp, udp } return")
	line(" th dport != 53 return")
	line(" fib daddr type local return")
	line(" ip saddr @reserved return")
	line(" ip daddr @protected return")
	for _, d := range s.Clients {
		if d.Policy != "proxy" || !d.DNS {
			line(" ip saddr %s return", d.IP)
			if v6 != "" {
				line(" ether saddr %s return", d.MAC)
			}
		}
	}
	line(" ip saddr %s ip daddr != 224.0.0.0/3 counter dnat ip to %s", s.CIDR, s.LAN)
	if v6 != "" {
		line(" ip6 daddr @lan6 return")
		line(" ip6 saddr @lan6 ip6 daddr 2000::/3 counter dnat ip6 to %s", v6)
	}
	line(" }")
	if v6 != "" {
		line(" chain dns6_guard { type filter hook input priority -5; policy accept;")
		line(" meta nfproto != ipv6 return")
		line(" ip6 daddr != %s return", v6)
		line(" meta l4proto != { tcp, udp } return")
		line(" th dport != 53 return")
		line(" iifname \"lo\" return")
		line(" iifname != %q drop", s.Interface)
		for _, d := range s.Clients {
			if !d.DNS || d.Policy == "off" || d.Policy == "deny" {
				line(" ether saddr %s drop", d.MAC)
			}
		}
		line(" ip6 saddr fe80::/10 return")
		line(" ip6 saddr @lan6 return")
		line(" drop")
		line(" }")
	}
	return b.String()
}
