package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"os/exec"
	"sort"
	"strconv"
	"strings"
	"time"
)

const networkService = "560-gateway-dns.service"
const dnsFile = "/var/lib/560-gateway/dns/dnsmasq.conf"
const ledger = State + "/resources.json"

type Lease struct {
	Trusted                                     DNSHealth
	Tun, TunCreated, Route6, Rule6              bool
	LastRepair                                  int64
	GatewayProbe                                int64
	GatewayFailed                               int
	LastProbe                                   int64
	DNSFailed                                   bool
	Owner, Boot, Sum, Interface, Prior, Applied string
	R                                           Resources
	Route, Rule, DNS, Forward, Degraded         bool
}

func boot() string {
	b, _ := os.ReadFile("/proc/sys/kernel/random/boot_id")
	return strings.TrimSpace(string(b))
}
func loadLease() (Lease, error) {
	var l Lease
	b, e := os.ReadFile(ledger)
	if os.IsNotExist(e) {
		return l, nil
	}
	if e != nil || json.Unmarshal(b, &l) != nil || boot() == "" {
		return l, Conflict
	}
	if l.Boot != boot() {
		return Lease{}, nil
	}
	return l, nil
}
func (l Lease) save() error {
	if Atomic(ledger, JSON(l)) != nil {
		return Offline
	}
	return nil
}

type route struct {
	Pref                    string
	State                   []string
	Table                   any
	Dst, Gateway, Dev, Type string
	IIF                     string `json:"iif"`
	Priority                int
	Fwmark, Fwmask          any
}

func ipJSON(args ...string) ([]route, error) {
	return ipFamily("-4", args...)
}
func ipFamily(family string, args ...string) ([]route, error) {
	b, e := Run(3, "ip", append([]string{family, "-j"}, args...)...)
	var rows []route
	if e != nil || json.Unmarshal(b, &rows) != nil {
		return nil, Offline
	}
	return rows, nil
}
func number(v any) int { n, _ := strconv.ParseUint(fmt.Sprint(v), 0, 32); return int(n) }
func (l Lease) resources() (Resources, []netip.Prefix, []string, error) {
	rules, e := ipJSON("rule", "show")
	if e != nil {
		return Resources{}, nil, nil, e
	}
	routes, e := ipJSON("route", "show", "table", "all")
	if e != nil {
		return Resources{}, nil, nil, e
	}
	tables, priorities := map[int]bool{}, map[int]bool{}
	used := uint32(0xff0000)
	var nets []netip.Prefix
	var routers []string
	for _, x := range rules {
		if l.Rule && (x.IIF == "" || x.IIF == l.Interface) && x.Priority == l.R.Priority && number(x.Table) == l.R.Table && number(x.Fwmark) == l.R.Mark && number(x.Fwmask) == l.R.Mark {
			continue
		}
		priorities[x.Priority] = true
		tables[number(x.Table)] = true
		if x.Fwmark != nil {
			mask := number(x.Fwmask)
			if mask == 0 {
				mask = number(x.Fwmark)
			}
			used |= uint32(mask)
		}
	}
	for _, x := range routes {
		if l.Route && number(x.Table) == l.R.Table && ownedRoute(x, l.Tun) {
			continue
		}
		tables[number(x.Table)] = true
		if x.Gateway != "" {
			routers = append(routers, x.Gateway)
		}
		if x.Dst != "default" && x.Dst != "" && x.Type != "broadcast" {
			p, err := netip.ParsePrefix(x.Dst)
			if err != nil {
				if ip, err := netip.ParseAddr(x.Dst); err == nil {
					p = netip.PrefixFrom(ip, 32)
				}
			}
			if p.IsValid() && p.Bits() > 0 {
				nets = append(nets, p)
			}
		}
	}
	if _, err := net.InterfaceByName("tailscale0"); err == nil {
		st, e := (Tailscale{}).Status()
		if e != nil || st.BackendState != "Running" {
			return Resources{}, nil, nil, errors.New("组网状态未知，暂停旁路变更")
		}
		for _, peer := range st.Peers {
			for _, raw := range peer.AllowedIPs {
				p, e := netip.ParsePrefix(raw)
				if e != nil {
					return Resources{}, nil, nil, Conflict
				}
				if p.Addr().Is4() && p.Bits() > 0 {
					nets = append(nets, p)
				}
			}
		}
	}
	sort.Slice(nets, func(i, j int) bool { return nets[i].String() < nets[j].String() })
	if l.R.Mark != 0 {
		if tables[l.R.Table] || priorities[l.R.Priority] || used&uint32(l.R.Mark) != 0 {
			return Resources{}, nil, nil, Conflict
		}
		return l.R, nets, routers, nil
	}
	r, e := allocate(used, tables, priorities)
	return r, nets, routers, e
}
func networkSettings(s Settings) (Settings, error) {
	n := Settings{Kind: "network", Gateway: s.Gateway, Failure: s.Failure, ViaProxy: s.ViaProxy, TailDomain: s.TailDomain, TailResolver: s.TailResolver, ReverseCIDR: s.ReverseCIDR, DNSFallback: s.DNSFallback, InternalTest: s.InternalTest, Interface: s.Interface, LAN: s.LAN, CIDR: s.CIDR, Router: s.Router, IPv4: s.IPv4, NAT: s.NAT, DNS: s.DNS, Upstream: s.Upstream, Domain: s.Domain, Resolver: s.Resolver, Cache: s.Cache, TestDomain: s.TestDomain, Enabled: s.Enabled, Clients: s.Clients}
	switch s.WorkMode {
	case "", "tproxy":
	case "explicit":
		n.WorkMode = "explicit"
		n.Enabled, n.DNS, n.ViaProxy = false, false, false
	case "tun":
		if n.Enabled {
			n.WorkMode = "tun"
		}
	default:
		return n, Invalid
	}
	if n.Enabled {
		n.IPv6 = s.IPv6
		if s.AutoIPv6 {
			if !s.IPv6 || !n.Gateway || !s.SmartDNS || !n.DNS {
				return n, errors.New("IPv6 自动接管需要整段接管、IPv6 和智能 DNS")
			}
			n.AutoIPv6 = true
		}
		if (n.IPv6 || n.WorkMode == "tun") && !n.Gateway {
			return n, errors.New("TUN 和 IPv6 需要整段接管")
		}
		if s.SmartDNS && n.DNS {
			n.SmartDNS = true
			n.ViaProxy = true
		}
	}
	if n.Gateway && n.Enabled {
		n.Transparent = true
	}
	if len(n.Clients) == 0 && !n.Gateway {
		for _, ip := range s.Devices {
			n.Clients = append(n.Clients, Device{IP: ip, Policy: "proxy", Failure: s.Failure, DNS: s.DNS})
		}
	}
	// Whole-LAN policies do not need per-device overrides, even when paused.
	if len(n.Clients) == 0 && !n.Gateway && !n.Enabled && n.WorkMode != "explicit" {
		return Settings{Kind: "network"}, nil
	}
	if len(n.Clients) > 128 {
		return n, Invalid
	}
	hasDNS := n.Gateway
	for i, d := range n.Clients {
		if len(d.Name) > 96 || d.IP == n.Router {
			return n, Invalid
		}
		if d.MAC != "" {
			v, e := net.ParseMAC(d.MAC)
			if e != nil || len(v) != 6 {
				return n, Invalid
			}
		}
		switch d.Policy {
		case "proxy":
			n.Transparent = true
			if d.Failure != "direct" && d.Failure != "block" {
				return n, errors.New("每台代理设备必须明确指定故障策略")
			}
		case "direct", "off", "mesh":
		case "deny":
			n.Clients[i].DNS = false
		default:
			return n, Invalid
		}
		if d.DNS && d.Policy != "off" && d.Policy != "deny" {
			hasDNS = true
		}
		n.Devices = append(n.Devices, d.IP)
	}
	if !n.Enabled {
		n.Transparent = false
	}
	if n.SmartDNS && !n.Transparent {
		return n, errors.New("智能 DNS 需要启用代理接管")
	}
	if !validDevices(n) || n.Enabled && !n.IPv4 {
		return n, errors.New("请核对 LAN 接口、地址、网段、设备地址和 IPv4 确认")
	}
	if e := checkGateway(n); e != nil {
		return n, e
	}
	if n.Router != "" {
		p, _ := netip.ParsePrefix(n.CIDR)
		ip, e := netip.ParseAddr(n.Router)
		if e != nil || !p.Contains(ip) || ip.String() == n.LAN {
			return n, Invalid
		}
	}
	if n.DNS {
		if !hasDNS {
			return n, errors.New("请选择允许解析 DNS 的设备")
		}
		if n.Cache == 0 {
			n.Cache = 256
		}
		if e := validateDNS(&n); e != nil {
			return n, e
		}
		if n.TestDomain == "" {
			n.TestDomain = "example.com"
		}
		if !hostOK(n.TestDomain) || net.ParseIP(n.TestDomain) != nil {
			return n, Invalid
		}
	}
	return n, nil
}
func localIP(a netip.Addr) bool {
	ifs, _ := net.InterfaceAddrs()
	for _, i := range ifs {
		if p, e := netip.ParsePrefix(i.String()); e == nil && a == p.Addr() {
			return true
		}
	}
	return false
}
func validateDNS(n *Settings) error {
	if n.Cache < 1 || n.Cache > 4096 {
		return Invalid
	}
	if n.ViaProxy {
		n.Upstream = ""
	} else if n.Upstream == "" {
		return errors.New("请填写上游 DNS 或选择内核 DNS")
	}
	for _, addr := range []string{n.Upstream, n.DNSFallback} {
		if addr == "" {
			continue
		}
		a, e := netip.ParseAddr(addr)
		if e != nil || !a.Is4() || !public(a) || localIP(a) {
			return errors.New("DNS 上游需为外部 IPv4 地址")
		}
		for _, p := range localNets() {
			if p.Contains(a) {
				return Conflict
			}
		}
	}
	if n.DNSFallback != "" && n.DNSFallback == n.Upstream {
		return Invalid
	}
	var suffixes []string
	for _, pair := range [][2]string{{n.Domain, n.Resolver}, {n.TailDomain, n.TailResolver}} {
		domain, addr := pair[0], pair[1]
		if domain == "" && addr == "" {
			continue
		}
		a, e := netip.ParseAddr(addr)
		if e != nil || !a.Is4() || (!a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)) || localIP(a) || addr == n.LAN || !hostOK(domain) || net.ParseIP(domain) != nil {
			return errors.New("域名后缀与内网或组网解析器必须成对设置，禁止指向本机")
		}
		for _, existing := range suffixes {
			if strings.EqualFold(existing, domain) {
				return Invalid
			}
		}
		suffixes = append(suffixes, domain)
	}
	if n.ReverseCIDR != "" {
		p, e := netip.ParsePrefix(n.ReverseCIDR)
		if e != nil || !p.Addr().Is4() || p != p.Masked() || !p.Addr().IsPrivate() || p.Bits() < 8 || p.Bits()%8 != 0 || n.Resolver == "" {
			return errors.New("反向解析需要内部 DNS 和按字节对齐的私有网段")
		}
	}
	if n.InternalTest != "" {
		match := false
		for _, d := range suffixes {
			match = match || strings.HasSuffix("."+strings.ToLower(n.InternalTest), "."+strings.ToLower(d))
		}
		if !hostOK(n.InternalTest) || !match {
			return errors.New("内部探测域名必须属于已配置的后缀")
		}
	}
	return nil
}
func dnsConfig(s Settings) string {
	if Lightweight() {
		s.Cache = min(s.Cache, 128)
	}
	if s.ViaProxy {
		s.Upstream = "127.0.0.1#" + strconv.Itoa(s.dnsPort())
	}
	text := fmt.Sprintf("port=53\nno-resolv\nno-hosts\nno-poll\nbind-interfaces\nlisten-address=%s\nserver=%s\ncache-size=%d\ndns-forward-max=64\nedns-packet-max=1232\nlocal=/localhost/\nlocal=/local/\nbogus-priv\nstop-dns-rebind\naddress=/gateway560.home.arpa/%s\n", s.LAN, s.Upstream, s.Cache, s.LAN)
	if addr := lanDNS6(s); addr != "" {
		text += "listen-address=" + addr + "\n"
	}
	if s.Domain != "" {
		text += fmt.Sprintf("server=/%s/%s\nrebind-domain-ok=/%s/\n", s.Domain, s.Resolver, s.Domain)
	}
	if s.TailDomain != "" {
		text += fmt.Sprintf("server=/%s/%s\nrebind-domain-ok=/%s/\n", s.TailDomain, s.TailResolver, s.TailDomain)
	}
	if s.ReverseCIDR != "" {
		text += fmt.Sprintf("rev-server=%s,%s\n", s.ReverseCIDR, s.Resolver)
	}
	if s.DNSFallback != "" {
		text += "strict-order\nserver=" + s.DNSFallback + "\n"
	}
	if Lightweight() {
		text = strings.Replace(text, "dns-forward-max=64", "dns-forward-max=32", 1)
	}
	return text
}
func probeDNS(s Settings) error {
	for _, name := range []string{"gateway560.home.arpa", s.TestDomain, s.InternalTest} {
		if name == "" {
			continue
		}
		ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
		resolver := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, net.JoinHostPort(s.LAN, "53"))
		}}
		ips, e := resolver.LookupIP(ctx, "ip4", name+".")
		cancel()
		if e != nil || len(ips) == 0 || name == "gateway560.home.arpa" && ips[0].String() != s.LAN {
			return errors.New("专用 DNS 解析检查失败，请检查上游、内部后缀与探测域名")
		}
	}
	return nil
}
func pipeline(bin, input string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = strings.NewReader(input)
	if cmd.Run() != nil {
		return errors.New("内核或组件无法应用该配置，请检查能力和冲突")
	}
	return nil
}
func (l Lease) owned() (bool, error) {
	b, e := Run(3, "nft", "list", "tables")
	if e != nil {
		return false, Offline
	}
	if !strings.Contains("\n"+string(b), "\ntable inet gateway560\n") {
		return false, nil
	}
	b, e = Run(3, "nft", "-s", "list", "table", "inet", "gateway560")
	if e != nil || l.Owner == "" || !strings.Contains(string(b), "gw560-"+l.Owner) || l.Sum != "" && l.Sum != rulesHash(b) {
		return false, errors.New("自有规则与记录不一致，保留现场并停止修改")
	}
	return true, nil
}
func (l Lease) render(s Settings, nets []netip.Prefix, healthy bool) (string, error) {
	if s.Gateway {
		return l.gatewayRules(s, nets, healthy)
	}
	// An independent forward guard prevents a missing listener from silently bypassing a block policy.
	base := s
	base.Failure = "block"
	base.Devices = nil
	var dns, block, all, mesh, denied []string
	for _, d := range s.Clients {
		if d.Policy == "deny" {
			denied = append(denied, d.IP)
			continue
		}
		if d.Policy == "off" {
			continue
		}
		if s.DNS && d.DNS {
			dns = append(dns, d.IP)
		}
		if d.Policy == "mesh" {
			mesh = append(mesh, d.IP)
			continue
		}
		all = append(all, d.IP)
		if d.Policy == "direct" {
			continue
		}
		if healthy {
			base.Devices = append(base.Devices, d.IP)
		}
		if d.Failure == "block" {
			block = append(block, d.IP)
		}
	}
	if len(all) == 0 && len(dns) == 0 && len(mesh) == 0 && len(denied) == 0 {
		return "", Invalid
	}
	// Render builds the protected destination set and the ingress checks.
	if len(base.Devices) == 0 {
		base.Devices = s.Devices
		healthy = false
		base.Failure = "direct"
	}
	base.NAT = false
	rules, e := Render(base, l.R, nets, healthy)
	if e != nil {
		return "", e
	}
	rules = strings.Replace(rules, "table inet gateway560 {", fmt.Sprintf("table inet gateway560 {\n comment \"gw560-%s\"", l.Owner), 1)
	var extra strings.Builder
	if len(all) > 0 {
		extra.WriteString(meterRules(s.Interface, "{ "+strings.Join(all, ", ")+" }", "@protected", 4))
	}
	fmt.Fprintf(&extra, "chain transit { type filter hook forward priority -5; policy accept;\n iifname != %q return\n meta nfproto != ipv4 return\n", s.Interface)
	if len(denied) > 0 {
		fmt.Fprintf(&extra, "ip saddr { %s } drop\n", strings.Join(denied, ", "))
	}
	if len(mesh) > 0 {
		fmt.Fprintf(&extra, "ip saddr { %s } oifname \"tailscale0\" return\nip saddr { %s } drop\n", strings.Join(mesh, ", "), strings.Join(mesh, ", "))
	}
	if len(block) > 0 {
		fmt.Fprintf(&extra, "ip saddr { %s } ip daddr != @protected meta l4proto { tcp, udp } th dport != 53 drop\n", strings.Join(block, ", "))
	}
	if l.Forward {
		extra.WriteString("ct state established,related return\n")
		if len(all) > 0 {
			fmt.Fprintf(&extra, "ip saddr { %s } oifname %q return\n", strings.Join(all, ", "), s.Interface)
		}
		extra.WriteString("drop\n")
	}
	extra.WriteString("}\n")
	if s.NAT && len(all) > 0 {
		fmt.Fprintf(&extra, "chain post { type nat hook postrouting priority srcnat; policy accept; iifname %q oifname %q ip saddr { %s } ip daddr != @protected masquerade; }\n", s.Interface, s.Interface, strings.Join(all, ", "))
	}
	if len(all) > 0 {
		fmt.Fprintf(&extra, "chain redirects { type filter hook output priority filter; policy accept; oifname %q ip daddr { %s } icmp type redirect drop; }\n", s.Interface, strings.Join(all, ", "))
	}
	if len(dns) > 0 {
		fmt.Fprintf(&extra, "chain dns { type filter hook input priority -5; policy accept; ip daddr != %s return; meta l4proto { tcp, udp } th dport 53 iifname \"lo\" return; iifname %q ip saddr { %s } return; meta l4proto { tcp, udp } th dport 53 drop; }\n", s.LAN, s.Interface, strings.Join(dns, ", "))
	}
	return strings.TrimSuffix(rules, "}\n") + extra.String() + "}\n", nil
}
