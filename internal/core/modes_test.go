package core

import (
	"os"
	"strings"
	"testing"
)

func TestSmartDNSGatewayScope(t *testing.T) {
	s := Settings{Gateway: true, DNS: true, IPv6: true, Interface: "eth0", LAN: "192.168.1.1", CIDR: "192.168.1.0/24",
		Clients: []Device{{IP: "192.168.1.9", MAC: "02:00:00:00:00:09", Policy: "deny"}}}
	if s.smartDNSRules("fe80::2") != "" {
		t.Fatal("unexpected DNS capture")
	}
	s.SmartDNS = true
	r := s.smartDNSRules("fe80::2")
	if !strings.Contains(r, "policy accept;\n meta nfproto != ipv6 return\n ip6 daddr != fe80::2 return") {
		t.Fatal("IPv6 input guard must skip IPv4 before evaluating address matches")
	}
	for _, want := range []string{"ip daddr @protected return", "ip saddr @reserved return", "ip saddr 192.168.1.9 return", "ether saddr 02:00:00:00:00:09 drop", "iifname != \"eth0\" drop", "th dport != 53 return", "dnat ip to 192.168.1.1", "ip6 daddr @lan6 return", "dnat ip6 to fe80::2"} {
		if !strings.Contains(r, want) {
			t.Fatal(want, r)
		}
	}
	if strings.Contains(s.smartDNSRules(""), "ip6") {
		t.Fatal("no IPv6 listener")
	}
	s.Gateway = false
	if s.smartDNSRules("fe80::2") != "" {
		t.Fatal("device mode")
	}
}

func TestCategoriesAndSmartDNS(t *testing.T) {
	sites, e := os.ReadFile("../../docs/ai-proxy-sites.txt")
	if e != nil {
		t.Fatal(e)
	}
	p := Profile{Proxies: []Node{{Type: "vless", Name: "node", UDP: true}}}
	r, e := cleanPolicy(&RoutePolicy{ProxySites: append(strings.Fields(string(sites)), "192.0.2.0/24"), DirectSites: []string{"#直连", "local.google.com"}}, p)
	if e != nil || len(siteRules(r.ProxySites)) != len(r.ProxySites)-4 || hasSites([]string{"#标题"}) {
		t.Fatal(r, e)
	}
	m := map[string]any{}
	if e = smartResolver(m, p, Settings{Routing: r}); e != nil {
		t.Fatal(e)
	}
	policy := m["dns"].(Map)["nameserver-policy"].(Map)
	for _, name := range []string{"chatgpt.com", "gemini.google.com", "google.com", "googlevideo.com"} {
		if !strings.HasSuffix(policy["+."+name].([]string)[0], "#node") {
			t.Fatal(name)
		}
	}
	if policy["+.local.google.com"].([]string)[0] != "223.5.5.5" || policy["+.#chatgpt"] != nil || policy["+.192.0.2.0/24"] != nil {
		t.Fatal(policy)
	}
	if _, e := cleanPolicy(&RoutePolicy{ProxySites: []string{"#"}}, p); e == nil {
		t.Fatal("empty heading")
	}
}
func TestSmartGatewayKeepsOverridesBeforeCN(t *testing.T) {
	p := Profile{Proxies: []Node{{Type: "vless", Name: "node", UDP: true}}, Rules: []string{"DOMAIN,example.org,node", "MATCH,node"}}
	for _, smart := range []bool{false, true} {
		s := Settings{Mode: "rule", Gateway: true, Transparent: true, SmartDNS: smart}
		m := map[string]any{}
		if err := addRouting(m, p, s, []Map{{"name": "gateway-transparent"}}); err != nil {
			t.Fatal(err)
		}
		want := "DOMAIN,example.org,node|RULE-SET,gw-ai-direct,DIRECT,no-resolve|RULE-SET,gw-ai-proxy,node,no-resolve|MATCH,node"
		if smart {
			want = strings.TrimSuffix(want, "MATCH,node") + "RULE-SET,gw-cn,DIRECT|MATCH,node"
		}
		if got := strings.Join(m["rules"].([]string), "|"); got != want {
			t.Fatal(got)
		}
	}
}
func TestBrowserResolvesBeforeCN(t *testing.T) {
	r := browserRules(&RoutePolicy{ProxySites: []string{"#AI", "chatgpt.com"}, DirectSites: []string{"direct.test"}}, "node")
	if strings.Join(r[len(r)-6:], "|") != "RULE-SET,gw-bypass,DIRECT|RULE-SET,gw-force,node|RULE-SET,gw-ai-direct,DIRECT|RULE-SET,gw-ai-proxy,node|RULE-SET,gw-cn,DIRECT|MATCH,node" {
		t.Fatal(r)
	}
	if !strings.Contains(strings.Join(r, "|"), "127.0.0.0/8,REJECT") {
		t.Fatal("loopback exposed")
	}
}
func TestAvoidLoops(t *testing.T) {
	rules := withoutLoops([]Node{{Server: "203.0.113.8", Port: 443}}, []string{"MATCH,node"})
	if len(rules) != 2 || rules[0] != "AND,((DST-PORT,443),(IP-CIDR,203.0.113.8/32,no-resolve)),DIRECT" || rules[1] != "MATCH,node" {
		t.Fatal(rules)
	}
}
func TestIngressModes(t *testing.T) {
	n := Settings{Enabled: true, Gateway: true, Transparent: true, IPv6: true, DNS: true, SmartDNS: true, WorkMode: "tun", Interface: "eth0"}
	p := (Settings{}).withIngress(n, Settings{})
	if !p.SmartDNS || !p.IPv6 || p.WorkMode != "tun" {
		t.Fatal(p)
	}
	n.Enabled = false
	n.WorkMode = "explicit"
	p = p.withIngress(n, Settings{})
	if p.Transparent || p.Gateway || p.SmartDNS || p.IPv6 {
		t.Fatal(p)
	}
	if !ownedRoute(route{Dev: tunName, Dst: "default"}, true) || ownedRoute(route{Dev: tunName, Gateway: "10.0.0.1", Dst: "default"}, true) {
		t.Fatal("route ownership")
	}
	l := Lease{R: Resources{Mark: 1}}
	n.Failure = "block"
	v, e := l.v6Chain(n, true, []string{"2001:db8::/64"})
	if e != nil || !strings.Contains(v, "tproxy ip6") || !strings.Contains(v, "ct direction reply return") {
		t.Fatal(v, e)
	}
	v, e = l.v6Chain(n, false, []string{"2001:db8::/64"})
	if e != nil || strings.Contains(v, "tproxy") || !strings.Contains(v, "denied drop") {
		t.Fatal(v, e)
	}
}
