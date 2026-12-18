package core

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"sort"
	"strings"
	"time"
	"unicode"
)

// Routes are shared by the explicit proxy and both transparent entry points.
// Never interpolate the original text in a Mihomo rule.
type RoutePolicy struct {
	AllowProxyQUIC          bool `json:",omitempty"`
	Strategy, Primary       string
	ProxySites, DirectSites []string
	Assignments             []SourceRoute
}
type SourceRoute struct{ IP, Mode, Node string }

const poolName = "GW560-Auto"

func siteName(s string) (string, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if len(s) > 512 {
		return "", Invalid
	}
	if p, e := netip.ParsePrefix(s); e == nil {
		if p.Bits() == 0 || p.Addr().Is4In6() || p != p.Masked() {
			return "", Invalid
		}
		return p.String(), nil
	}
	if a, e := netip.ParseAddr(s); e == nil && a.Zone() == "" {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()).String(), nil
	}
	if strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://") {
		u, e := url.Parse(s)
		if e != nil || u.User != nil || u.Hostname() == "" {
			return "", Invalid
		}
		s = u.Hostname()
	}
	s = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(s, "*."), "."), ".")
	if !strings.Contains(s, ".") || !hostOK(s) {
		return "", Invalid
	}
	if a, e := netip.ParseAddr(s); e == nil {
		return netip.PrefixFrom(a, a.BitLen()).String(), nil
	}
	return s, nil
}
func cleanPolicy(r *RoutePolicy, p Profile) (*RoutePolicy, error) {
	if r == nil {
		return nil, nil
	}
	if len(r.ProxySites)+len(r.DirectSites) > 2176 || len(r.Assignments) > 128 {
		return nil, Invalid
	}
	c := &RoutePolicy{Strategy: r.Strategy, Primary: r.Primary, AllowProxyQUIC: r.AllowProxyQUIC}
	if c.Strategy == "" {
		c.Strategy = "fixed"
	}
	if c.Strategy != "fixed" && c.Strategy != "fallback" && c.Strategy != "url-test" {
		return nil, Invalid
	}
	seen := map[string]int{}
	headings, entries := 0, 0
	for idx, list := range [][]string{r.ProxySites, r.DirectSites} {
		for i, raw := range list {
			if strings.TrimSpace(raw) == "" {
				continue
			}
			line := strings.TrimSpace(raw)
			if strings.HasPrefix(line, "#") {
				headings++
				if headings > 128 || strings.TrimSpace(line[1:]) == "" || len([]rune(line[1:])) > 80 || strings.IndexFunc(line, unicode.IsControl) >= 0 {
					return nil, fmt.Errorf("第 %d 行分类无效，标题限 1–80 字，共最多 128 个", i+1)
				}
				if idx == 0 {
					c.ProxySites = append(c.ProxySites, line)
				} else {
					c.DirectSites = append(c.DirectSites, line)
				}
				continue
			}
			entries++
			if entries > 2048 {
				return nil, Invalid
			}
			s, e := siteName(raw)
			if e != nil {
				return nil, fmt.Errorf("%s第 %d 行无效，请填写域名、网址、IP 或标准 CIDR", []string{"代理列表", "直连列表"}[idx], i+1)
			}
			if x, ok := seen[s]; ok {
				if x != idx {
					return nil, errors.New("同一目标不能同时出现在代理与直连列表")
				}
				continue
			}
			seen[s] = idx
			if idx == 0 {
				c.ProxySites = append(c.ProxySites, s)
			} else {
				c.DirectSites = append(c.DirectSites, s)
			}
		}
	}
	allowed := map[string]bool{}
	for _, n := range p.Proxies {
		if n.Type == "vless" && n.UDP {
			allowed[n.Name] = true
		}
	}
	if c.Strategy != "fixed" {
		if len(allowed) < 2 {
			return nil, errors.New("自动选择至少需要两个启用 UDP 的 VLESS 节点")
		}
		for _, n := range p.Proxies {
			if n.Name == poolName {
				return nil, Invalid
			}
		}
		for _, g := range p.Groups {
			if g.Name == poolName {
				return nil, Invalid
			}
		}
	}
	if c.Primary != "" && !allowed[c.Primary] {
		return nil, errors.New("所选默认节点不可用，请先修改分流策略")
	}
	ips := map[string]bool{}
	for _, d := range r.Assignments {
		a, e := netip.ParseAddr(d.IP)
		if e != nil || !a.Is4() || (!a.IsPrivate() && !netip.MustParsePrefix("100.64.0.0/10").Contains(a)) || ips[d.IP] {
			return nil, errors.New("设备需使用不重复的局域网或组网 IPv4 地址")
		}
		if d.Mode != "smart" && d.Mode != "global" && d.Mode != "direct" {
			return nil, Invalid
		}
		if d.Node != "" && !allowed[d.Node] {
			return nil, errors.New("设备指定的 VLESS 节点已失效")
		}
		if d.Mode == "direct" {
			d.Node = ""
		}
		ips[d.IP] = true
		c.Assignments = append(c.Assignments, d)
	}
	if !c.AllowProxyQUIC && headings == 0 && len(seen) == 0 && len(ips) == 0 && c.Primary == "" && c.Strategy == "fixed" {
		return nil, nil
	}
	if len(allowed) == 0 {
		return nil, errors.New("分流需要支持 UDP 的 VLESS 节点")
	}
	return c, nil
}

func hasSites(list []string) bool {
	for _, line := range list {
		if !strings.HasPrefix(line, "#") {
			return true
		}
	}
	return false
}
func (p Settings) inspectLink() bool {
	// Rule mode needs hostname classification even with empty user lists.
	if p.Mode == "rule" {
		return true
	}
	return p.hasUserRoutes()
}
func (p Settings) hasUserRoutes() bool {
	r := p.Routing
	return r != nil && (len(r.Assignments) > 0 || hasSites(r.ProxySites) || hasSites(r.DirectSites))
}
func (p Settings) pool() bool {
	return p.Routing != nil && (p.Routing.Strategy == "url-test" || p.Routing.Strategy == "fallback")
}
func (p Settings) destination(base string) string {
	if p.pool() {
		return poolName
	}
	if p.Routing != nil && p.Routing.Primary != "" {
		return p.Routing.Primary
	}
	return base
}
func siteRules(list []string) []string {
	var out []string
	for _, s := range list {
		if strings.HasPrefix(s, "#") {
			continue
		}
		kind := "DOMAIN-SUFFIX"
		if p, e := netip.ParsePrefix(s); e == nil {
			kind = "IP-CIDR"
			if p.Addr().Is6() {
				kind = "IP-CIDR6"
			}
		}
		out = append(out, kind+","+s)
	}
	return out
}
func inlineRules(behavior string, items []string) Map {
	return Map{"type": "inline", "behavior": behavior, "payload": items}
}
func trafficRules(r *RoutePolicy, sources []LinkPeer, mode, dest string) []string {
	var out []string
	// Host and CIDR exclusions win over forced proxy entries. A direct-only
	// device stays direct; device overrides never grant admission to the LAN.
	group := func(prefix, policy, node string) {
		add := func(match, to string) {
			// Reject only where the next matching action would use a node.
			// Keep the same device and site predicates, including mesh peers.
			if !r.AllowProxyQUIC && to != "DIRECT" {
				parts := []string{"(NETWORK,UDP)", "(DST-PORT,443)"}
				if prefix != "" {
					parts = append(parts, "("+prefix+")")
				}
				if match != "MATCH" {
					parts = append(parts, "("+match+")")
				}
				out = append(out, "AND,("+strings.Join(parts, ",")+"),REJECT")
			}
			if prefix != "" && match != "MATCH" {
				match = "AND,((" + prefix + "),(" + match + "))"
			} else if prefix != "" {
				match = prefix
			}
			rule := match + "," + to
			// Sniffing can replace the TUN destination IP with a hostname.
			// The domestic CIDR set needs an address to match it.
			if match == "RULE-SET,gw-bypass" || match == "RULE-SET,gw-force" {
				rule += ",no-resolve"
			}
			out = append(out, rule)
		}
		if policy == "direct" {
			add("MATCH", "DIRECT")
			return
		}
		if hasSites(r.DirectSites) {
			add("RULE-SET,gw-bypass", "DIRECT")
		}
		if hasSites(r.ProxySites) {
			add("RULE-SET,gw-force", node)
		}
		if policy == "smart" {
			add("RULE-SET,gw-ai-direct", "DIRECT")
			add("RULE-SET,gw-ai-proxy", node)
			add("RULE-SET,gw-cn", "DIRECT")
		}
		add("MATCH", node)
	}
	for _, d := range r.Assignments {
		node := d.Node
		if node == "" {
			node = dest
		}
		group("SRC-IP-CIDR,"+d.IP+"/32", d.Mode, node)
		for _, p := range sources {
			if p.V4 == d.IP && p.V6 != "" {
				group("SRC-IP-CIDR,"+p.V6+"/128", d.Mode, node)
			}
		}
	}
	group("", mode, dest)
	return out
}

// Only bypass the actual proxy endpoint, never the entire hosting subnet.
func withoutLoops(nodes []Node, rules []string) []string {
	var guards []string
	for _, n := range nodes {
		if n.Port < 1 || n.Port > 65535 {
			continue
		}
		match := ""
		if ip, err := netip.ParseAddr(n.Server); err == nil && ip.Zone() == "" {
			kind := "IP-CIDR"
			if ip.Is6() {
				kind = "IP-CIDR6"
			}
			match = fmt.Sprintf("%s,%s/%d,no-resolve", kind, ip, ip.BitLen())
		} else if hostOK(n.Server) {
			match = "DOMAIN," + n.Server
		}
		if match != "" {
			guards = append(guards, fmt.Sprintf("AND,((DST-PORT,%d),(%s)),DIRECT", n.Port, match))
		}
	}
	return append(guards, rules...)
}

// Explicit HTTP CONNECT supplies a hostname, unlike a transparent ingress.
// Resolve via the configured split resolver before testing the CN IP set.
func browserRules(r *RoutePolicy, dest string) []string {
	rules := []string{"DOMAIN-SUFFIX,localhost,REJECT", "DOMAIN-SUFFIX,local,REJECT"}
	for _, cidr := range strings.Fields("0.0.0.0/8 127.0.0.0/8 10.0.0.0/8 172.16.0.0/12 192.168.0.0/16 169.254.0.0/16 100.64.0.0/10 224.0.0.0/3 ::/128 ::1/128 fc00::/7 fe80::/10 ff00::/8") {
		kind := "IP-CIDR"
		if strings.Contains(cidr, ":") {
			kind = "IP-CIDR6"
		}
		rules = append(rules, kind+","+cidr+",REJECT")
	}
	if hasSites(r.DirectSites) {
		rules = append(rules, "RULE-SET,gw-bypass,DIRECT")
	}
	if hasSites(r.ProxySites) {
		rules = append(rules, "RULE-SET,gw-force,"+dest)
	}
	return append(rules, "RULE-SET,gw-ai-direct,DIRECT", "RULE-SET,gw-ai-proxy,"+dest, "RULE-SET,gw-cn,DIRECT", "MATCH,"+dest)
}
func addRouting(m map[string]any, p Profile, s Settings, listeners []Map) error {
	r, e := cleanPolicy(s.Routing, p)
	if e != nil {
		return e
	}
	if r != nil && !r.AllowProxyQUIC && !s.hasUserRoutes() && !s.pool() && r.Primary == "" {
		r = nil
	}
	var names []string
	for _, n := range p.Proxies {
		if n.Type == "vless" && n.UDP {
			names = append(names, n.Name)
		}
	}
	if r == nil && !s.Gateway && (s.Mode != "rule" || len(names) == 0) {
		return nil
	}
	if s.Mode != "rule" {
		return errors.New("自定义分流和单网口网关需要按规则分流模式")
	}
	if r == nil {
		r = &RoutePolicy{Strategy: "fixed"}
	}
	if len(names) == 0 {
		return errors.New("请先添加支持 UDP 的 VLESS 节点")
	}
	if s.pool() {
		sort.SliceStable(names, func(i, j int) bool { return names[i] == r.Primary && names[j] != r.Primary })
		groups, _ := m["proxy-groups"].([]any)
		m["proxy-groups"] = append(groups, Map{"name": poolName, "type": r.Strategy, "proxies": names, "url": "https://www.gstatic.com/generate_204", "interval": 60, "lazy": false, "timeout": 5000, "tolerance": 50})
	}
	providers := Map{
		"gw-ai-proxy":  inlineRules("classical", siteRules(aiDomains(false))),
		"gw-ai-direct": inlineRules("classical", siteRules(aiDomains(true))),
	}
	if hasSites(r.ProxySites) {
		providers["gw-force"] = inlineRules("classical", siteRules(r.ProxySites))
	}
	if hasSites(r.DirectSites) {
		providers["gw-bypass"] = inlineRules("classical", siteRules(r.DirectSites))
	}
	dest := s.destination(names[0])
	// Explicit proxy retains all previous rules after site overrides.
	var first []string
	if hasSites(r.DirectSites) {
		first = append(first, "RULE-SET,gw-bypass,DIRECT,no-resolve")
	}
	if hasSites(r.ProxySites) {
		first = append(first, "RULE-SET,gw-force,"+dest+",no-resolve")
	}
	if s.pool() || r.Primary != "" {
		for i, v := range p.Rules {
			if strings.HasPrefix(v, "MATCH,") && v != "MATCH,DIRECT" && v != "MATCH,REJECT" {
				p.Rules[i] = "MATCH," + dest
			}
		}
	}
	// Keep subscription exceptions above the defaults and the catch-all last.
	i := len(p.Rules)
	if i > 0 && strings.HasPrefix(p.Rules[i-1], "MATCH,") {
		i--
	}
	first = append(first, p.Rules[:i]...)
	if i == len(p.Rules) || p.Rules[i] != "MATCH,REJECT" {
		first = append(first, "RULE-SET,gw-ai-direct,DIRECT,no-resolve", "RULE-SET,gw-ai-proxy,"+dest+",no-resolve")
	}
	if s.Gateway && s.SmartDNS && s.Transparent && i < len(p.Rules) && p.Rules[i] == "MATCH,"+dest {
		first = append(first, "RULE-SET,gw-cn,DIRECT")
	}
	m["rules"] = append(first, p.Rules[i:]...)
	subs := Map{}
	for _, l := range listeners {
		name := l["name"].(string)
		if name == "gateway-browser" {
			l["rule"] = "gateway-browser"
			subs["gateway-browser"] = browserRules(r, dest)
		} else if name == "gateway-transparent" || name == "gateway-v6" {
			if s.Gateway || s.Routing != nil {
				l["rule"] = "gateway-lan"
				subs["gateway-lan"] = withoutLoops(p.Proxies, trafficRules(r, nil, "smart", dest))
			}
		} else if s.ViaNode != "" {
			if s.inspectLink() {
				delete(l, "proxy")
				l["rule"] = "gateway-mesh"
				subs["gateway-mesh"] = withoutLoops(p.Proxies, trafficRules(r, s.Bindings, s.meshMode, s.destination(s.ViaNode)))
			} else {
				l["proxy"] = s.destination(s.ViaNode)
			}
		}
	}
	if len(subs) > 0 {
		providers["gw-cn"] = inlineRules("ipcidr", append(strings.Fields(cn4), strings.Fields(cn6)...))
		m["sub-rules"] = subs
	}
	if len(providers) > 0 {
		m["rule-providers"] = providers
	}
	return nil
}

func (p Settings) withIngress(lan, link Settings) Settings {
	p.Transparent = lan.requiresProxy()
	p.WorkMode = lan.WorkMode
	p.IPv6 = lan.Enabled && lan.IPv6
	p.SmartDNS = lan.Enabled && lan.SmartDNS && lan.DNS
	p.Gateway = lan.Enabled && lan.Gateway
	p.ViaNode = link.ViaNode
	p.Bindings = link.Bindings
	p.meshMode = link.Mode
	return p
}
func (j *Journal) applyProxy(p Settings) error {
	if e := j.start(p); e != nil {
		return e
	}
	if j.Network.Enabled && j.Network.SmartDNS {
		// Drop answers cached under the previous site's DNS policy.
		if _, err := Run(4, "systemctl", "kill", "--kill-who=main", "--signal=HUP", networkService); err != nil {
			return err
		}
	}
	if j.Link.Enabled && j.Proxy.inspectLink() != p.inspectLink() || j.Link.Enabled && j.Change.Status == "rolling_back" {
		l := j.Link
		l.inspect = p.inspectLink()
		return linkInstall(l, false, false)
	}
	return nil
}

type SwitchEvent struct {
	At   int64
	Node string
}

func (j *Journal) observePool() error {
	if !j.Proxy.Enabled || !j.Proxy.pool() || active(j.Change.Status) {
		return nil
	}
	var current struct{ Now string }
	if controller(j.Proxy, j.Secret, "GET", "proxies/"+poolName, nil, &current) != nil || current.Now == "" {
		return nil
	}
	if len(j.Switches) > 0 && j.Switches[0].Node == current.Now {
		return nil
	}
	j.Switches = append([]SwitchEvent{{At: time.Now().Unix(), Node: current.Now}}, j.Switches[:min(11, len(j.Switches))]...)
	return j.save()
}

func (j *Journal) gatewayProbe() bool {
	p, e := Parse(j.Proxy.YAML)
	if e != nil {
		return false
	}
	for _, n := range p.Proxies {
		if n.Type == "vless" && n.UDP {
			_, e = proxyAPI(Request{Op: "delay", ID: j.Proxy.destination(n.Name)}, j.Proxy, j.Secret)
			return e == nil
		}
	}
	return false
}
