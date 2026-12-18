package core

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sort"
	"strconv"
	"strings"
)

const tunName = "gw560tun"

// A link-local listener stays on the LAN even when the ISP changes prefixes.
func lanDNS6(s Settings) string {
	if !s.Gateway || !s.IPv6 || !s.DNS || !s.SmartDNS {
		return ""
	}
	iface, err := net.InterfaceByName(s.Interface)
	if err != nil {
		return ""
	}
	addrs, _ := iface.Addrs()
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is6() && p.Addr().IsLinkLocalUnicast() {
			return p.Addr().String()
		}
	}
	return ""
}

const tunForward = "/proc/sys/net/ipv4/conf/" + tunName + "/forwarding"
const tunPath = "/sys/class/net/" + tunName + "/"

// The agent owns the link. The unprivileged proxy only attaches to its queue.
func (l *Lease) ensureTun(check bool) error {
	if !exists("/dev/net/tun") || !exists("/usr/lib/560-gateway/gateway-dial") {
		return errors.New("缺少 TUN 设备或网关启动器")
	}
	if exists(tunPath + "ifindex") {
		if !l.TunCreated || readTrim(tunPath+"ifalias") != "gw560-"+l.Owner {
			return Conflict
		}
	} else {
		if check {
			return nil
		}
		l.TunCreated = true
		if err := l.save(); err != nil {
			return err
		}
		if _, err := Run(4, "ip", "tuntap", "add", "dev", tunName, "mode", "tun", "user", "gw560-proxy"); err != nil {
			return err
		}
		if _, err := Run(4, "ip", "link", "set", "dev", tunName, "alias", "gw560-"+l.Owner); err != nil {
			Run(4, "ip", "tuntap", "del", "dev", tunName, "mode", "tun")
			return err
		}
	}
	if check {
		return nil
	}
	if err := os.WriteFile(tunForward, []byte("1"), 0600); err != nil {
		return err
	}
	if readTrim("/proc/sys/net/ipv4/conf/all/rp_filter") == "1" || readTrim("/proc/sys/net/ipv4/conf/"+tunName+"/rp_filter") == "1" {
		if err := os.WriteFile("/proc/sys/net/ipv4/conf/"+tunName+"/rp_filter", []byte("2"), 0600); err != nil {
			return err
		}
	}
	_, err := Run(4, "ip", "link", "set", "dev", tunName, "mtu", "1400", "up")
	return err
}
func (l *Lease) releaseTun() error {
	if !l.TunCreated {
		return nil
	}
	if exists(tunPath + "ifindex") {
		if readTrim(tunPath+"ifalias") != "gw560-"+l.Owner {
			return Conflict
		}
		if _, err := Run(4, "ip", "tuntap", "del", "dev", tunName, "mode", "tun"); err != nil {
			return err
		}
	}
	l.TunCreated = false
	return l.save()
}

// IPv6 is intercepted locally in both modes. Never enable global IPv6
// forwarding or announce a competing default router to the LAN.
func (l Lease) ipv6Rules(s Settings, healthy bool) (string, error) {
	iface, err := net.InterfaceByName(s.Interface)
	if err != nil {
		return "", err
	}
	as, err := iface.Addrs()
	if err != nil {
		return "", err
	}
	var networks []string
	for _, a := range as {
		p, e := netip.ParsePrefix(a.String())
		if e == nil && p.Addr().Is6() && p.Addr().IsGlobalUnicast() && p.Bits() >= 48 && p.Bits() <= 64 {
			networks = append(networks, p.Masked().String())
		}
	}
	if len(networks) == 0 {
		return "", errors.New("LAN 缺少可用 IPv6 前缀")
	}
	sort.Strings(networks)
	return l.v6Chain(s, healthy, networks)
}
func (l Lease) v6Chain(s Settings, healthy bool, networks []string) (string, error) {
	var b strings.Builder
	fmt.Fprintf(&b, " set lan6 { type ipv6_addr; flags interval; auto-merge; elements = { %s } }\n", strings.Join(networks, ", "))
	fmt.Fprintf(&b, " chain pre6 { type filter hook prerouting priority mangle; policy accept;\n iifname != %q return\n ip6 saddr != @lan6 return\n meta nfproto != ipv6 return\n ct direction reply return\n fib daddr type local return\n ip6 daddr @lan6 return\n ip6 daddr != 2000::/3 return\n meta l4proto != { tcp, udp } return\n", s.Interface)
	for _, d := range s.Clients {
		mac, err := net.ParseMAC(d.MAC)
		if err != nil || len(mac) != 6 {
			return "", errors.New("IPv6 设备策略需要填写 MAC")
		}
		switch d.Policy {
		case "direct":
			fmt.Fprintf(&b, " ether saddr %s return\n", mac)
		case "deny", "off", "mesh":
			fmt.Fprintf(&b, " ether saddr %s drop\n", mac)
		case "proxy":
			if !healthy {
				action := "drop"
				if d.Failure == "direct" {
					action = "return"
				}
				fmt.Fprintf(&b, " ether saddr %s %s\n", mac, action)
			}
		}
	}
	if lanDNS6(s) != "" {
		b.WriteString(" meta l4proto { tcp, udp } th dport 53 return\n")
	}
	if healthy {
		fmt.Fprintf(&b, " meta mark 0 meta l4proto { tcp, udp } tproxy ip6 to [::1]:%d meta mark set meta mark | %#x counter name diverted accept\n", s.transparentPort(), l.R.Mark)
	}
	if s.Failure == "block" {
		b.WriteString(" counter name denied drop\n")
	}
	b.WriteString(" }\n")
	return b.String(), nil
}

func smartResolver(m map[string]any, p Profile, s Settings) error {
	r, err := cleanPolicy(s.Routing, p)
	if err != nil {
		return err
	}
	local := s.ProxyDNS
	if local == "" {
		local = "223.5.5.5"
	}
	policy := Map{}
	dest := ""
	for _, n := range p.Proxies {
		if n.Type == "vless" && n.UDP {
			dest = s.destination(n.Name)
			break
		}
	}
	if dest == "" || strings.ContainsAny(dest, "#&=") {
		return errors.New("智能 DNS 需要有效的代理节点名称")
	}
	trusted := []string{"https://1.1.1.1/dns-query#" + dest, "https://8.8.8.8/dns-query#" + dest}
	if s.Mode == "rule" {
		aiDNS(policy, r, local, trusted)
	}
	if s.Gateway {
		for _, name := range dnsChecks {
			if r == nil || !matchesSuffix(name, r.DirectSites...) {
				policy[name] = trusted
			}
		}
	}
	if r != nil {
		for _, site := range r.ProxySites {
			if strings.HasPrefix(site, "#") || strings.Contains(site, "/") {
				continue
			}
			if !matchesSuffix(site, r.DirectSites...) {
				policy["+."+site] = trusted
			}
		}
		for _, site := range r.DirectSites {
			if !strings.HasPrefix(site, "#") && !strings.Contains(site, "/") {
				policy["+."+site] = []string{local}
			}
		}
	}
	m["dns"] = Map{
		"enable": true, "listen": "127.0.0.1:" + strconv.Itoa(s.dnsPort()),
		"enhanced-mode": "redir-host", "ipv6": s.IPv6, "use-hosts": false,
		"nameserver": []string{local}, "default-nameserver": []string{local},
		"proxy-server-nameserver": []string{local}, "nameserver-policy": policy,
		"fallback": trusted, "fallback-lazy-query": true,
		"fallback-filter": Map{"geoip": false, "ipcidr": outsideDomestic(s.IPv6)},
	}
	return nil
}
