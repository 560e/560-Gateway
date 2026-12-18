package core

import (
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
)

func (l Lease) forwardPath() string { return "/proc/sys/net/ipv4/conf/" + l.Interface + "/forwarding" }
func readTrim(p string) string      { b, _ := os.ReadFile(p); return strings.TrimSpace(string(b)) }
func forwarding(s Settings) bool {
	if s.Gateway {
		return true
	}
	for _, d := range s.Clients {
		if d.Policy == "direct" || d.Policy == "proxy" || d.Policy == "mesh" {
			return true
		}
	}
	return false
}
func (l *Lease) batch(rules string, check bool) error {
	found, e := l.owned()
	if e != nil {
		return e
	}
	if !found && rules != "" {
		rules = fmt.Sprintf("create table inet gateway560 { comment \"gw560-%s\"; }\n", l.Owner) + rules
	}
	if !found && l.Sum != "" {
		return Conflict
	}
	if found {
		rules = "delete table inet gateway560\n" + rules
	}
	if rules == "" {
		return nil
	}
	if e = pipeline("nft", rules, "-c", "-f", "-"); e != nil || check {
		return e
	}
	l.Sum = ""
	if e = l.save(); e != nil {
		return e
	}
	if e = pipeline("nft", rules, "-f", "-"); e != nil {
		return e
	}
	if ok, e := l.owned(); e != nil {
		return e
	} else if ok {
		b, e := Run(3, "nft", "-s", "list", "table", "inet", "gateway560")
		if e != nil {
			return e
		}
		l.Sum = rulesHash(b)
	}
	return l.save()
}
func ownedRoute(r route, tun bool) bool {
	if r.Dst != "default" || r.Gateway != "" {
		return false
	}
	if tun {
		return r.Dev == tunName && (r.Type == "" || r.Type == "unicast")
	}
	return r.Dev == "lo" && r.Type == "local"
}
func (l *Lease) routing(enable bool) error { return l.familyRouting("-4", enable, false) }
func (l *Lease) familyRouting(family string, enable, check bool) error {
	routeOwned, ruleOwned := &l.Route, &l.Rule
	tun := l.Tun && family == "-4"
	dest := "0.0.0.0/0"
	if family == "-6" {
		routeOwned, ruleOwned = &l.Route6, &l.Rule6
		dest = "::/0"
	}
	table := strconv.Itoa(l.R.Table)
	ipRule := func(verb string) error {
		// Tailscale uses src_valid_mark. Only marked packets from the LAN
		// may enter this table, never the kernel's reverse lookup or local dials.
		args := []string{family, "rule", verb, "priority", strconv.Itoa(l.R.Priority), "fwmark", fmt.Sprintf("%d/%d", l.R.Mark, l.R.Mark), "table", table}
		if verb == "add" {
			args = append(args, "iif", l.Interface)
		}
		_, e := Run(4, "ip", args...)
		return e
	}
	ipRoute := func(verb string) error {
		if tun {
			_, e := Run(4, "ip", family, "route", verb, "default", "dev", tunName, "table", table)
			return e
		}
		_, e := Run(4, "ip", family, "route", verb, "local", dest, "dev", "lo", "table", table)
		return e
	}
	routes, e := ipFamily(family, "route", "show", "table", "all")
	if e != nil {
		return e
	}
	rules, e := ipFamily(family, "rule", "show")
	if e != nil {
		return e
	}
	haveRoute, haveRule, legacy := false, false, false
	for _, r := range routes {
		if number(r.Table) == l.R.Table {
			if !(*routeOwned) || !ownedRoute(r, tun) || haveRoute {
				return Conflict
			}
			haveRoute = true
		}
	}
	for _, r := range rules {
		if number(r.Table) == l.R.Table || r.Priority == l.R.Priority {
			if !(*ruleOwned) || r.Priority != l.R.Priority || number(r.Table) != l.R.Table || number(r.Fwmark) != l.R.Mark || number(r.Fwmask) != l.R.Mark || haveRule {
				return Conflict
			}
			if r.IIF != "" && r.IIF != l.Interface {
				return Conflict
			}
			legacy = r.IIF == ""
			haveRule = true
		}
	}
	if check || enable && haveRoute && haveRule && !legacy {
		return nil
	}
	if enable {
		if !haveRoute {
			(*routeOwned) = true
			if l.save() != nil || ipRoute("add") != nil {
				return Offline
			}
		}
		if haveRule && legacy {
			if err := ipRule("del"); err != nil {
				return err
			}
			haveRule = false
		}
		if !haveRule {
			(*ruleOwned) = true
			if l.save() != nil || ipRule("add") != nil {
				return Offline
			}
		}
	} else {
		if haveRule && ipRule("del") != nil {
			return Offline
		}
		if haveRoute && ipRoute("del") != nil {
			return Offline
		}
		(*ruleOwned) = false
		(*routeOwned) = false
	}
	return l.save()
}
func (l *Lease) clear() error {
	if l.Owner == "" {
		return nil
	}
	if _, e := l.owned(); e != nil {
		return e
	}
	if l.DNS {
		if _, e := Run(10, "systemctl", "stop", networkService); e != nil {
			return e
		}
		l.DNS = false
	}
	if l.Forward && exists(l.forwardPath()) && readTrim(l.forwardPath()) == "1" {
		if e := os.WriteFile(l.forwardPath(), []byte("0"), 0600); e != nil {
			return Offline
		}
	}
	if l.Rule || l.Route {
		if e := l.routing(false); e != nil {
			return e
		}
	}
	if l.Rule6 || l.Route6 {
		if e := l.familyRouting("-6", false, false); e != nil {
			return e
		}
	}
	if e := l.releaseTun(); e != nil {
		return e
	}
	if e := l.batch("", false); e != nil {
		return e
	}
	*l = Lease{Boot: boot()}
	return l.save()
}
func conflictCheck() error {
	if _, e := hookCheck(); e != nil {
		return e
	}
	b, e := Run(4, "nft", "-s", "list", "ruleset")
	if e != nil {
		return e
	}
	foreign := regexp.MustCompile("(?ms)^table inet gateway560 \\{.*?^\\}").ReplaceAllString(string(b), "")
	if strings.Contains(foreign, "table inet gw560_link {") {
		l, err := readLinkLease()
		if err != nil {
			return err
		}
		if ok, _, e := l.owned(); !ok || e != nil {
			return Conflict
		}
		foreign = regexp.MustCompile("(?ms)^table inet gw560_link [^{]*[{].*?^}").ReplaceAllString(foreign, "")
	}
	if regexp.MustCompile(`(?i)tproxy|shellcrash|auto_redirect|hook (prerouting|forward|input)[^;]*; policy drop|meta mark set (0x[[:xdigit:]]{1,4}|[1-9][0-9]{0,3})\b`).MatchString(foreign) {
		return errors.New("存在冲突的透明代理、标记或默认丢弃策略")
	}
	if readTrim("/proc/net/ip_tables_names") != "" {
		legacy, e := Run(3, "iptables-legacy-save")
		if e != nil || regexp.MustCompile(`TPROXY|:FORWARD DROP|:INPUT DROP|ShellCrash`).Match(legacy) {
			return errors.New("无法排除旧版 iptables 冲突")
		}
	}
	return nil
}
func (s Settings) requiresProxy() bool { return s.Enabled && s.Transparent }
func (l *Lease) prepare(s Settings, healthy bool) (string, error) {
	if !s.Enabled {
		return "", nil
	}
	if !validDevices(s) || boot() == "" {
		return "", Conflict
	}
	if l.Owner == "" {
		l.Owner = Token()[:16]
		l.Interface = s.Interface
		l.Boot = boot()
	} else if l.Interface != s.Interface {
		return "", errors.New("切换接口前请先停用旧策略")
	}
	for _, device := range s.Clients {
		if device.Policy == "mesh" {
			if _, e := net.InterfaceByName("tailscale0"); e != nil {
				return "", errors.New("仅组网策略需要已连接的 tailscale0")
			}
		}
	}
	if err := conflictCheck(); err != nil {
		return "", err
	}
	r, nets, gateways, e := l.resources()
	if e != nil {
		return "", e
	}
	l.R = r
	if s.IPv6 {
		if e := l.familyRouting("-6", true, true); e != nil {
			return "", e
		}
	}
	if s.WorkMode == "tun" {
		if e := l.ensureTun(true); e != nil {
			return "", e
		}
	}
	for _, ip := range s.Devices {
		for _, gw := range gateways {
			if ip == gw {
				return "", errors.New("上游路由器不能作为接管设备")
			}
		}
	}
	if s.Router != "" {
		found := false
		for _, gw := range gateways {
			found = found || gw == s.Router
		}
		if !found {
			return "", errors.New("主路由与实际路由表不符")
		}
	}
	if l.Prior == "" {
		l.Prior = readTrim(l.forwardPath())
	}
	if l.Prior != "0" && l.Prior != "1" {
		return "", Offline
	}
	if !l.Forward && l.Prior == "0" && forwarding(s) {
		if readTrim(l.forwardPath()) != "0" {
			return "", Conflict
		}
		l.Forward = true
	}
	if s.DNS && !l.DNS {
		tcp, e := net.Listen("tcp4", s.LAN+":53")
		if e != nil {
			return "", errors.New("DNS TCP 端口被占用")
		}
		tcp.Close()
		udp, e := net.ListenPacket("udp4", s.LAN+":53")
		if e != nil {
			return "", errors.New("DNS UDP 端口被占用")
		}
		udp.Close()
		if e = pipeline("dnsmasq", dnsConfig(s), "--test", "--conf-file=-"); e != nil {
			return "", e
		}
	}
	rules, e := l.render(s, nets, healthy)
	if e != nil {
		return "", e
	}
	if e = l.batch(rules, true); e != nil {
		return "", e
	}
	return rules, nil
}
func (l *Lease) install(s Settings, rules string, healthy bool) error {
	if !s.Enabled {
		return l.clear()
	}
	if e := l.save(); e != nil {
		return e
	}
	if l.DNS {
		if _, e := Run(8, "systemctl", "stop", networkService); e != nil {
			return e
		}
		l.DNS = false
	}
	if l.Tun != (s.WorkMode == "tun") {
		if l.Route || l.Rule {
			if e := l.routing(false); e != nil {
				return e
			}
		}
		l.Tun = s.WorkMode == "tun"
	}
	if s.IPv6 || l.Rule6 || l.Route6 {
		if e := l.familyRouting("-6", s.IPv6, false); e != nil {
			return e
		}
	}
	if s.Transparent {
		if e := l.routing(true); e != nil {
			return e
		}
	}
	if e := l.batch(rules, false); e != nil {
		return e
	}
	if !s.Transparent && (l.Rule || l.Route) {
		if e := l.routing(false); e != nil {
			return e
		}
	}
	if !l.Tun {
		if e := l.releaseTun(); e != nil {
			return e
		}
	}
	if l.Forward {
		v := "0"
		if forwarding(s) {
			v = "1"
		}
		if e := os.WriteFile(l.forwardPath(), []byte(v), 0600); e != nil {
			return Offline
		}
		if v == "0" {
			l.Forward = false
		}
	}
	if s.DNS {
		if Atomic(dnsFile, []byte(dnsConfig(s))) != nil || groupRead(dnsFile, "gw560-dns") != nil {
			return Offline
		}
		l.DNS = true
		if l.save() != nil {
			return Offline
		}
		if _, e := Run(10, "systemctl", "restart", networkService); e != nil {
			return e
		}
		time.Sleep(300 * time.Millisecond)
		if e := probeDNS(s); e != nil {
			return e
		}
	}
	l.LastProbe = time.Now().Unix()
	l.Trusted = DNSHealth{}
	l.DNSFailed = false
	l.Applied = Hash([]byte(rules))
	l.Degraded = !healthy
	return l.save()
}
func (j *Journal) planLAN(s Settings, c *Change) error {
	n, e := networkSettings(s)
	if e != nil {
		return e
	}
	if n.AutoIPv6 && !j.Network.AutoIPv6 {
		if _, reason := routerCandidate(n); reason != "" {
			return errors.New(reason)
		}
	}
	if needsMesh(j.Mesh) && !n.Gateway && !j.Network.Gateway && ((j.Network.Enabled && forwarding(j.Network)) != (n.Enabled && forwarding(n)) || j.Network.Interface != n.Interface) {
		return errors.New("切换旁路转发前请先撤回组网发布，完成后可重新发布")
	}
	if n.Gateway && n.Enabled {
		if _, e := Generate(j.Proxy.withIngress(n, j.Link), j.Secret); e != nil {
			return e
		}
		if e := meshForward(j.Mesh, true, n); e != nil {
			return e
		}
	}
	c.Before = j.Network
	c.Before.Kind = "network"
	if (n.requiresProxy() || n.WorkMode == "explicit") && !j.Proxy.Enabled {
		return errors.New("请先启用并确认显式代理")
	}
	if n.ViaProxy && n.DNS && n.Enabled {
		if !j.Proxy.Enabled || !n.SmartDNS && (j.Proxy.ProxyDNS == "" || n.DNSFallback == j.Proxy.ProxyDNS) {
			return errors.New("请先在代理总览开启内核 DNS")
		}
		n.DNSPort = j.Proxy.dnsPort()
	}
	n.TProxyPort = j.Proxy.transparentPort()
	if n.requiresProxy() {
		n.Listener = "127.0.0.1"
		if !j.Network.requiresProxy() {
			tcp, e := net.Listen("tcp4", "127.0.0.1:"+strconv.Itoa(n.transparentPort()))
			if e != nil {
				return errors.New("透明代理 TCP 端口冲突")
			}
			tcp.Close()
			udp, e := net.ListenPacket("udp4", "127.0.0.1:"+strconv.Itoa(n.transparentPort()))
			if e != nil {
				return errors.New("透明代理 UDP 端口冲突")
			}
			udp.Close()
		}
	}
	c.After = n
	l, e := loadLease()
	if e != nil {
		return e
	}
	if n.Enabled {
		if l.Owner == "" {
			l.Owner = c.ID[:16]
		}
		l.Interface = n.Interface
		if j.Network.Enabled && j.Network.Interface != n.Interface {
			return Conflict
		}
		l.Boot = boot()
		rules, e := l.prepare(n, true)
		if e != nil {
			return e
		}
		c.Rules = rules
		c.R = l.R
	}
	return nil
}
func (j *Journal) transition(from, to Settings, review *Change) error {
	l, e := loadLease()
	if e != nil {
		return e
	}
	if from.Gateway && !to.Gateway || from.Gateway && !to.Enabled {
		if e = meshForward(j.Mesh, false, to); e != nil {
			return e
		}
	}
	if !to.Enabled {
		if e = l.clear(); e != nil {
			return e
		}
		if from.requiresProxy() && j.Proxy.Enabled {
			return startProxy(j.Proxy.withIngress(to, j.Link), j.Secret)
		}
		return nil
	}
	if l.Owner == "" && review != nil {
		l.Owner = review.ID[:16]
		l.Interface = to.Interface
		l.Boot = boot()
	}
	rules, e := l.prepare(to, true)
	if e != nil {
		return e
	}
	if review != nil && (rules != review.Rules || review.R != l.R) {
		return Conflict
	}
	if to.WorkMode == "tun" {
		if e := l.ensureTun(false); e != nil {
			return e
		}
	}
	if (from.requiresProxy() != to.requiresProxy() || from.Gateway != to.Gateway || from.WorkMode != to.WorkMode || from.IPv6 != to.IPv6 || from.SmartDNS != to.SmartDNS) && j.Proxy.Enabled {
		p := j.Proxy.withIngress(to, j.Link)
		if e = startProxy(p, j.Secret); e != nil {
			return e
		}
	}
	if to.requiresProxy() && !listenerHealthy(j.Proxy.withIngress(to, j.Link)) {
		return errors.New("透明代理监听未就绪")
	}
	if to.Gateway {
		l.GatewayProbe = 0
		l.GatewayFailed = 0
	}
	if e = l.install(to, rules, true); e != nil {
		return e
	}
	if to.Gateway {
		return meshForward(j.Mesh, false, to)
	}
	return nil
}
func (j *Journal) healthy() bool {
	if !j.Proxy.Enabled {
		return false
	}
	if _, e := proxyAPI(Request{Op: "proxy/status"}, j.Proxy, j.Secret); e != nil {
		return false
	}
	return listenerHealthy(j.Proxy.withIngress(j.Network, j.Link))
}
func (j *Journal) monitor() error {
	n := j.Network
	if !n.Enabled || active(j.Change.Status) {
		return nil
	}
	l, e := loadLease()
	if e != nil {
		return e
	}
	if l.Owner == "" {
		return Conflict
	}
	if ok, e := l.owned(); e != nil || !ok {
		if l.DNS {
			Run(6, "systemctl", "stop", networkService)
		}
		return Conflict
	}
	if l.Forward && forwarding(n) && validDevices(n) && readTrim(l.forwardPath()) == "0" {
		if err := os.WriteFile(l.forwardPath(), []byte("1"), 0600); err != nil {
			return err
		}
	}
	interval := int64(60)
	if n.SmartDNS && n.Gateway && l.Trusted.Checked == 0 && len(checkNames(n, j.Proxy)) > 0 {
		interval = 10
	}
	if n.DNS && time.Now().Unix()-l.LastProbe >= interval {
		l.LastProbe = time.Now().Unix()
		j.monitorDNS(&l)
		l.DNSFailed = probeDNS(n) != nil
		if l.DNSFailed && l.DNS {
			if _, err := Run(8, "systemctl", "restart", networkService); err == nil {
				time.Sleep(300 * time.Millisecond)
				l.DNSFailed = probeDNS(n) != nil
			}
		}
		if e := l.save(); e != nil {
			return e
		}
	}
	healthy := !n.Transparent || j.healthy()
	if !healthy && j.Proxy.Enabled && time.Now().Unix()-l.LastRepair >= 90 {
		l.LastRepair = time.Now().Unix()
		if err := l.save(); err != nil {
			return err
		}
		if n.WorkMode != "tun" || l.ensureTun(false) == nil {
			if j.start(j.Proxy) == nil {
				healthy = j.healthy()
				l.GatewayProbe = 0
			}
		}
	}
	if healthy && n.Gateway {
		now := time.Now().Unix()
		if now-l.GatewayProbe >= 30 {
			l.GatewayProbe = now
			if j.gatewayProbe() {
				l.GatewayFailed = 0
			} else {
				l.GatewayFailed++
			}
			if err := l.save(); err != nil {
				return err
			}
		}
		healthy = l.GatewayFailed < 2 && l.Trusted.Failures < 2
	}
	_, nets, _, err := l.resources()
	if err == nil && (!validDevices(n) || conflictCheck() != nil) {
		err = Conflict
	}
	if err == nil && n.Transparent {
		err = l.routing(true)
	}
	if err == nil && n.IPv6 {
		err = l.familyRouting("-6", true, false)
	}
	if err != nil {
		n.Clients = append([]Device(nil), n.Clients...)
		healthy = false
		n.Failure = "block"
		for i := range n.Clients {
			if n.Clients[i].Policy == "proxy" {
				n.Clients[i].Failure = "block"
			}
		}
	}
	rules, e := l.render(n, nets, healthy)
	if e != nil {
		return e
	}
	if l.Applied != Hash([]byte(rules)) {
		if e = l.batch(rules, false); e != nil {
			return e
		}
		l.Applied = Hash([]byte(rules))
		l.Degraded = !healthy
		return l.save()
	}
	return nil
}
