package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"

	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"

	"regexp"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const Max = 1024 * 1024

type Node struct {
	Name, Type, Server, Username, Password, Cipher, UUID, SNI string
	Port                                                      int
	TLS, UDP                                                  bool
	Network                                                   string            `yaml:"network,omitempty"`
	Servername                                                string            `yaml:"servername,omitempty"`
	AlterID                                                   int               `yaml:"alterId,omitempty"`
	WS                                                        *WebSocketOptions `yaml:"ws-opts,omitempty"`
	GRPC                                                      *GRPCOptions      `yaml:"grpc-opts,omitempty"`
	Flow                                                      string            `yaml:"flow,omitempty" json:",omitempty"`
	Fingerprint                                               string            `yaml:"client-fingerprint,omitempty" json:",omitempty"`
	ALPN                                                      []string          `yaml:"alpn,omitempty" json:",omitempty"`
	Reality                                                   *RealityOptions   `yaml:"reality-opts,omitempty" json:",omitempty"`
}
type WebSocketOptions struct {
	Path    string
	Headers struct{ Host string }
}
type GRPCOptions struct {
	Service string `yaml:"grpc-service-name"`
}
type RealityOptions struct {
	PublicKey string `yaml:"public-key"`
	ShortID   string `yaml:"short-id"`
}
type Group struct {
	Name, Type string
	Proxies    []string
	Use        []string `yaml:"use,omitempty"`
	URL        string   `yaml:"url,omitempty"`
	Interval   int      `yaml:"interval,omitempty"`
}
type Profile struct {
	Proxies []Node  `yaml:"proxies"`
	Groups  []Group `yaml:"proxy-groups"`
	Rules   []string
}

func validNode(n *yaml.Node, d int, count *int) bool {
	*count++
	if d > 12 || *count > 25000 || n.Anchor != "" || n.Alias != nil || n.Kind == yaml.AliasNode || len(n.Value) > 4096 || n.Style&yaml.TaggedStyle != 0 {
		return false
	}
	for _, c := range n.Content {
		if !validNode(c, d+1, count) {
			return false
		}
	}
	return true
}

var nameRE = regexp.MustCompile(`^[\p{L}\p{N} _().+\-]{1,80}$`)

func nameOK(s string) bool {
	return nameRE.MatchString(s) && s != "." && s != ".." && strings.TrimSpace(s) == s
}
func hostOK(h string) bool {
	if net.ParseIP(h) != nil {
		return true
	}
	if len(h) > 253 {
		return false
	}
	for _, p := range strings.Split(h, ".") {
		if !hostPattern.MatchString(p) {
			return false
		}
	}
	return true
}
func Parse(input string) (Profile, error) {
	if links := vlessText(input); links != "" {
		normalized, err := vlessYAML(links)
		if err != nil {
			return Profile{}, err
		}
		input = normalized
	}
	return parseYAML(input)
}

func parseYAML(input string) (Profile, error) {
	var p Profile
	var tree yaml.Node
	count := 0
	if len(input) > Max || yaml.Unmarshal([]byte(input), &tree) != nil || !validNode(&tree, 0, &count) || len(tree.Content) != 1 {
		return p, Invalid
	}
	root := tree.Content[0]
	if root.Kind != yaml.MappingNode {
		return p, Invalid
	}
	for i := 0; i < len(root.Content); i += 2 {
		switch root.Content[i].Value {
		case "proxies", "rules", "proxy-groups", "mode", "log-level", "ipv6", "port", "mixed-port", "socks-port", "allow-lan", "bind-address", "unified-delay", "tcp-concurrent", "profile":
		default:
			return p, errors.New("仅接受 proxies、proxy-groups 与 rules，请移除运行参数")
		}
	}
	if len(root.Content) == 0 {
		return p, Invalid
	}
	if tree.Decode(&p) != nil || len(p.Proxies) > 500 || len(p.Groups) > 64 || len(p.Rules) > 2000 {
		return p, Invalid
	}
	names := map[string]bool{"DIRECT": true, "REJECT": true, "GLOBAL": true}
	for _, n := range p.Proxies {
		if !nameOK(n.Name) || names[n.Name] || !hostOK(n.Server) || n.Port < 1 || n.Port > 65535 {
			return p, Invalid
		}
		if n.Network != "" && n.Network != "tcp" && n.Network != "ws" && n.Network != "grpc" {
			return p, Invalid
		}
		if n.AlterID < 0 || n.AlterID > 65535 || n.GRPC != nil && (n.Network != "grpc" || len(n.GRPC.Service) > 256 || strings.ContainsAny(n.GRPC.Service, "\r\n")) || n.WS != nil && (n.Network != "ws" || len(n.WS.Path) > 2048) {
			return p, errors.New("传输参数与节点类型不匹配")
		}
		if n.SNI != "" && !hostOK(n.SNI) || n.Servername != "" && !hostOK(n.Servername) || n.WS != nil && (strings.ContainsAny(n.WS.Path, "\r\n") || n.WS.Headers.Host != "" && !hostOK(n.WS.Headers.Host)) {
			return p, Invalid
		}
		if err := n.validateVLESSOptions(); err != nil {
			return p, err
		}
		switch n.Type {
		case "ss":
			if n.Cipher == "" || n.Password == "" {
				return p, Invalid
			}
		case "trojan":
			if n.Password == "" {
				return p, Invalid
			}
		case "vless", "vmess":
			if n.UUID == "" {
				return p, Invalid
			}
		case "socks5", "http":
		default:
			return p, Invalid
		}
		names[n.Name] = true
	}
	for idx, g := range p.Groups {
		if len(g.Use) > 0 {
			return p, Invalid
		}
		p.Groups[idx].URL = ""
		p.Groups[idx].Interval = 0
		if g.Type == "url-test" || g.Type == "fallback" {
			p.Groups[idx].URL = "https://www.gstatic.com/generate_204"
			p.Groups[idx].Interval = 600
		} else if g.Type != "select" {
			return p, Invalid
		}
		if !nameOK(g.Name) || names[g.Name] || len(g.Proxies) == 0 {
			return p, Invalid
		}
		for _, v := range g.Proxies {
			if !names[v] || v == "GLOBAL" {
				return p, Invalid
			}
		}
		names[g.Name] = true
	}
	seenRules := map[string]bool{}
	for i, r := range p.Rules {
		k := strings.ToLower(r)
		if ix := strings.LastIndex(k, ","); ix >= 0 {
			k = k[:ix]
		}
		if seenRules[k] {
			return p, errors.New("检测到重复或冲突的分流条件")
		}
		seenRules[k] = true
		a := strings.Split(r, ",")
		if !names[a[len(a)-1]] || a[len(a)-1] == "GLOBAL" {
			return p, Invalid
		}
		if a[0] == "MATCH" && len(a) == 2 && i == len(p.Rules)-1 {
			continue
		}
		if len(a) != 3 {
			return p, Invalid
		}
		switch a[0] {
		case "DOMAIN", "DOMAIN-SUFFIX":
			if !hostOK(a[1]) {
				return p, Invalid
			}
		case "DOMAIN-KEYWORD":
			if len(a[1]) == 0 || len(a[1]) > 128 || strings.ContainsAny(a[1], " \n\r\t") {
				return p, Invalid
			}
		case "DST-PORT":
			v, e := strconv.Atoi(a[1])
			if e != nil || v < 1 || v > 65535 {
				return p, Invalid
			}
		case "IP-CIDR", "IP-CIDR6":
			if pref, e := netip.ParsePrefix(a[1]); e != nil || pref.Addr().Is4() != (a[0] == "IP-CIDR") {
				return p, Invalid
			}
		default:
			return p, Invalid
		}
	}
	if len(p.Rules) == 0 {
		dest := "DIRECT"
		if len(p.Groups) > 0 {
			dest = p.Groups[0].Name
		} else if len(p.Proxies) > 0 {
			dest = p.Proxies[0].Name
		}
		p.Rules = []string{"MATCH," + dest}
	}
	return p, nil
}
func Generate(s Settings, secret string) ([]byte, error) {
	p, e := Parse(s.YAML)
	if e != nil {
		return nil, e
	}
	seen := map[int]bool{56080: true}
	for _, port := range []int{s.Port, s.controllerPort(), s.transparentPort(), s.dnsPort()} {
		if port < 1024 || port > 65535 || seen[port] {
			return nil, errors.New("代理、控制器、透明入口和 DNS 端口不得重复或占用保留端口")
		}
		seen[port] = true
	}
	if s.Mode != "rule" && s.Mode != "direct" && s.Mode != "global" {
		return nil, Invalid
	}
	b, e := yaml.Marshal(p)
	if e != nil {
		return nil, Invalid
	}
	var m map[string]any
	yaml.Unmarshal(b, &m)
	m["mixed-port"] = s.Port
	m["mode"] = s.Mode
	var listeners []Map
	if s.Transparent {
		if s.WorkMode == "tun" {
			listeners = append(listeners, Map{"name": "gateway-transparent", "type": "tun", "stack": "gvisor", "mtu": 1400, "device": tunName, "file-descriptor": 3, "auto-route": false, "auto-redirect": false, "inet4-address": []string{"198.18.0.1/30"}})
		} else {
			listeners = append(listeners, Map{"name": "gateway-transparent", "type": "tproxy", "port": s.transparentPort(), "listen": "127.0.0.1", "udp": true})
		}
		if s.IPv6 {
			listeners = append(listeners, Map{"name": "gateway-v6", "type": "tproxy", "listen": "::1", "port": s.transparentPort(), "udp": true})
		}
	}
	if s.ViaNode != "" {
		if e := linkNode(Settings{Enabled: true, ViaNode: s.ViaNode}, s); e != nil {
			return nil, e
		}
	}
	if s.ViaNode != "" || s.Transparent {
		// TPROXY receives only the original destination IP. Recover the public
		// host from the handshake so VLESS can resolve it at the remote end.
		m["sniffer"] = Map{
			"enable": true, "parse-pure-ip": true, "override-destination": true,
			"skip-src-address": []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "::1/128"},
			"skip-dst-address": []string{"127.0.0.0/8", "10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16", "100.64.0.0/10", "169.254.0.0/16", "::1/128", "fc00::/7", "fe80::/10"},
			"sniff": Map{
				"HTTP": Map{"ports": []int{80, 8080}},
				"TLS":  Map{"ports": []int{443, 8443}},
				"QUIC": Map{"ports": []int{443, 8443}},
			},
		}
		if s.Transparent {
			m["sniffer"].(Map)["skip-src-address"] = []string{"127.0.0.0/8", "::1/128"}
			if s.SmartDNS {
				// Prefer the handshake over a stale or shared DNS mapping, including QUIC.
				m["sniffer"].(Map)["force-dns-mapping"] = true
			}
		}
	}
	if s.ViaNode != "" {
		for idx, addr := range []string{"127.0.0.1", "::1"} {
			listeners = append(listeners, Map{"name": "mesh-exit-" + strconv.Itoa(4+idx*2), "type": "tproxy", "port": linkPort, "listen": addr, "udp": true, "proxy": s.ViaNode})
		}
	}
	// Loopback only. Clients using the dedicated local forward send
	// hostnames here, so resolution and IP classification stay on the gateway.
	if s.Gateway && s.Transparent && s.SmartDNS {
		listeners = append(listeners, Map{"name": "gateway-browser", "type": "http", "listen": "127.56.255.254", "port": 17894})
	}
	if e := addRouting(m, p, s, listeners); e != nil {
		return nil, e
	}
	listeners = delayListeners(listeners, s, p, secret)
	if len(listeners) > 0 {
		m["listeners"] = listeners
	}
	m["external-controller"] = "127.0.0.1:" + strconv.Itoa(s.controllerPort())
	if s.ProxyDNS != "" {
		a, e := netip.ParseAddr(s.ProxyDNS)
		if e != nil || !a.Is4() || !public(a) || localIP(a) {
			return nil, Invalid
		}
		m["dns"] = Map{"enable": true, "listen": "127.0.0.1:" + strconv.Itoa(s.dnsPort()), "enhanced-mode": "redir-host", "nameserver": []string{s.ProxyDNS}, "default-nameserver": []string{s.ProxyDNS}, "use-hosts": false, "ipv6": false}
	}
	if s.SmartDNS {
		if err := smartResolver(m, p, s); err != nil {
			return nil, err
		}
	}
	if err := accelerate(m, s.Acceleration); err != nil {
		return nil, err
	}
	if s.IPv6 {
		m["ipv6"] = true
		if dns, ok := m["dns"].(Map); ok {
			dns["ipv6"] = true
		}
	}
	m["secret"] = secret
	m["log-level"] = "silent"
	if Lightweight() {
		m["tcp-concurrent"] = false
		nodes, _ := m["proxies"].([]any)
		for _, raw := range nodes {
			if node, ok := raw.(map[string]any); ok {
				if smux, ok := node["smux"].(Map); ok {
					smux["max-connections"] = 2
				}
			}
		}
	}
	m["allow-lan"] = false
	if s.LAN != "" {
		if !regexp.MustCompile("^[a-zA-Z0-9_@.+-]{16,96}$").MatchString(s.Password) || !validDevices(s) {
			return nil, Invalid
		}
		var allowed = []string{s.LAN + "/32"}
		for _, ip := range s.Devices {
			allowed = append(allowed, ip+"/32")
		}
		m["allow-lan"] = true
		m["bind-address"] = s.LAN
		m["lan-allowed-ips"] = allowed
		m["authentication"] = []string{"gateway:" + s.Password}
	}
	return yaml.Marshal(m)
}
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() {
		return false
	}
	for _, r := range []string{"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4", "2001::/23", "2001:db8::/32", "2002::/16", "3fff::/20"} {
		if netip.MustParsePrefix(r).Contains(ip) {
			return false
		}
	}
	return ip.Is4() || netip.MustParsePrefix("2000::/3").Contains(ip)
}

type Grant struct {
	Scope     string
	PlainHTTP bool
}

func ValidURL(s string) bool { return (Grant{}).Valid(s) }
func (g Grant) Valid(s string) bool {
	u, e := url.Parse(s)
	if e != nil || len(s) > 2048 || u.User != nil || u.Fragment != "" || !hostOK(u.Hostname()) {
		return false
	}
	if !((u.Scheme == "https" && (u.Port() == "" || u.Port() == "443")) || (g.PlainHTTP && u.Scheme == "http" && (u.Port() == "" || u.Port() == "80"))) {
		return false
	}
	if g.Scope != "" {
		p, e := netip.ParsePrefix(g.Scope)
		if e != nil || p != p.Masked() || !p.Addr().Is4() || p.Bits() < 24 || !p.Addr().IsPrivate() {
			return false
		}
	}
	if a, err := netip.ParseAddr(u.Hostname()); err == nil {
		return g.Allows(a)
	}
	return true
}
func (g Grant) Allows(ip netip.Addr) bool {
	ip = ip.Unmap()
	if localIP(ip) {
		return false
	}
	if g.Scope == "" {
		return public(ip)
	}
	p, e := netip.ParsePrefix(g.Scope)
	return e == nil && p.Bits() >= 24 && ip.Is4() && ip.IsPrivate() && p.Contains(ip)
}
func (g Grant) download(s string) (string, error) {
	if !g.Valid(s) {
		return "", Invalid
	}
	start, _ := url.Parse(s)
	denied := errors.New("订阅地址或重定向超出授权范围")
	tr := &http.Transport{DisableKeepAlives: true, MaxResponseHeaderBytes: 16384, DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, e := net.SplitHostPort(addr)
		if e != nil {
			return nil, Invalid
		}
		ips, e := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if e != nil || len(ips) == 0 {
			return nil, Offline
		}
		for _, ip := range ips {
			if !g.Allows(ip) {
				return nil, denied
			}
		}
		return (&net.Dialer{}).DialContext(ctx, "tcp", net.JoinHostPort(ips[0].Unmap().String(), port))
	}}
	client := http.Client{Transport: tr, Timeout: 12 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || !g.Valid(r.URL.String()) || r.URL.Scheme != start.Scheme || g.Scope != "" && !strings.EqualFold(start.Host, r.URL.Host) {
			return denied
		}
		return nil
	}}
	resp, e := client.Get(s)
	if e != nil {
		if errors.Is(e, denied) {
			return "", denied
		}
		return "", errors.New("订阅连接失败，请检查域名、证书和超时")
	}
	defer resp.Body.Close()
	b, e := io.ReadAll(io.LimitReader(resp.Body, Max+1))
	if resp.StatusCode != 200 {
		return "", errors.New("订阅服务器返回 HTTP " + strconv.Itoa(resp.StatusCode))
	}
	if e != nil || len(b) > Max {
		return "", errors.New("订阅读取失败或内容超过 1 MiB")
	}
	return string(b), nil
}
func controller(s Settings, secret, method, path string, body []byte, dst any) error {
	r, e := http.NewRequest(method, "http://127.0.0.1:"+strconv.Itoa(s.controllerPort())+"/"+path, bytes.NewReader(body))
	if e != nil {
		return Invalid
	}
	r.Header.Set("Authorization", "Bearer "+secret)
	r.Header.Set("Content-Type", "application/json")
	c := http.Client{Timeout: 7 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, e := c.Do(r)
	if e != nil {
		return Offline
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		return Offline
	}
	if dst != nil && json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(dst) != nil {
		return Offline
	}
	return nil
}
func proxyAPI(q Request, s Settings, secret string) (any, error) {
	if !s.Enabled || secret == "" {
		return nil, Offline
	}
	switch q.Op {
	case "proxy/status":
		var v struct{ Version string }
		e := controller(s, secret, "GET", "version", nil, &v)
		return v, e
	case "proxy/traffic":
		var a struct {
			DownloadTotal, UploadTotal int64
			Connections                []struct{}
		}
		e := controller(s, secret, "GET", "connections", nil, &a)
		return Map{"down": a.DownloadTotal, "up": a.UploadTotal, "count": len(a.Connections)}, e
	case "proxy/groups":
		var g struct {
			Proxies map[string]struct {
				Now, Type string
				Alive     bool
				History   []struct {
					Time  string
					Delay int
				}
				All []string
			}
		}
		e := controller(s, secret, "GET", "proxies", nil, &g)
		return g, e
	}
	if !nameOK(q.ID) {
		return nil, Invalid
	}
	path := "proxies/" + url.PathEscape(q.ID)
	if q.Op == "select" && nameOK(q.Node) {
		return q.Node, controller(s, secret, "PUT", path, JSON(Map{"name": q.Node}), nil)
	}
	if q.Op == "delay" {
		var result struct{ Delay int }
		e := controller(s, secret, "GET", path+"/delay?timeout=4000&url=https%3A%2F%2Fwww.gstatic.com%2Fgenerate_204", nil, &result)
		return result, e
	}
	return nil, Invalid
}
func probe(s Settings, secret string) error {
	if _, e := proxyAPI(Request{Op: "proxy/status"}, s, secret); e != nil {
		return e
	}
	c := proxyClient(s, 6*time.Second)
	r, e := c.Get("https://www.gstatic.com/generate_204")
	if e != nil {
		return Offline
	}
	defer r.Body.Close()
	if r.StatusCode != 204 {
		return Offline
	}
	return nil
}
func proxyClient(s Settings, timeout time.Duration) *http.Client {
	host := "127.0.0.1"
	if s.LAN != "" {
		host = s.LAN
	}
	u := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, strconv.Itoa(s.Port))}
	if s.LAN != "" {
		u.User = url.UserPassword("gateway", s.Password)
	}
	return httpViaProxy(u, timeout)
}
func httpViaProxy(u *url.URL, timeout time.Duration) *http.Client {
	return &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(u), DisableKeepAlives: true, DisableCompression: true, MaxResponseHeaderBytes: 32768}, Timeout: timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}
func portsFree(s, old Settings) error {
	host := s.LAN
	if host == "" {
		host = "127.0.0.1"
	}
	if net.ParseIP(host) == nil || s.Port < 1024 || s.Port > 65535 {
		return Invalid
	}
	var addrs []string
	if s.ProxyDNS != "" && (!old.Enabled || old.ProxyDNS == "" || s.dnsPort() != old.dnsPort()) {
		addr := "127.0.0.1:" + strconv.Itoa(s.dnsPort())
		udp, e := net.ListenPacket("udp4", addr)
		if e != nil {
			return errors.New("内核 DNS 端口已占用")
		}
		udp.Close()
		addrs = append(addrs, addr)
	}
	if !old.Enabled || s.controllerPort() != old.controllerPort() {
		addrs = append(addrs, "127.0.0.1:"+strconv.Itoa(s.controllerPort()))
	}
	if !old.Enabled || s.Port != old.Port || s.LAN != old.LAN {
		addrs = append(addrs, net.JoinHostPort(host, strconv.Itoa(s.Port)))
	}
	for _, addr := range addrs {
		l, e := net.Listen("tcp4", addr)
		if e != nil {
			return errors.New("代理或控制器端口冲突，或地址未配置")
		}
		l.Close()
	}
	return nil
}
func startProxy(s Settings, secret string) error {
	const service = "560-gateway-mihomo.service"
	if !s.Enabled {
		_, e := Run(10, "systemctl", "stop", service)
		return e
	}
	b, e := Generate(s, secret)
	if e != nil {
		return e
	}
	f := ProxyDir + "/config.yaml"
	candidate := ProxyDir + "/candidate.yaml"
	defer os.Remove(candidate)
	if Atomic(candidate, b) != nil || groupRead(candidate, "gw560-proxy") != nil {
		return Offline
	}
	if _, e = Run(12, "systemctl", "start", "560-gateway-check.service"); e != nil {
		return errors.New("候选配置未通过 Mihomo 检查")
	}
	if os.Rename(candidate, f) != nil {
		return Offline
	}
	if _, e = Run(15, "systemctl", "restart", service); e != nil {
		return errors.New("Mihomo 检查或启动失败")
	}
	// Loading both CIDR families can take longer on ARM boards.
	attempts := 10
	if s.SmartDNS {
		attempts = 36
	}
	for i := 0; i < attempts; i++ {
		time.Sleep(250 * time.Millisecond)
		if _, e = proxyAPI(Request{Op: "proxy/status"}, s, secret); e == nil {
			time.Sleep(time.Second)
			return probe(s, secret)
		}
	}
	return Offline
}
