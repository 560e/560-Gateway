package core

import (
	"strings"
	"testing"
)

func TestSitePolicy(t *testing.T) {
	profile := Profile{Proxies: []Node{{Name: "a", Type: "vless", UDP: true}}}
	policy, err := cleanPolicy(&RoutePolicy{ProxySites: []string{"HTTPS://A.Example.com:443/test?a=1", "*.a.example.com", "203.0.113.1", "2001:db8::/32"}, DirectSites: []string{"b.example.org"}, Assignments: []SourceRoute{{IP: "192.168.1.9", Mode: "smart", Node: "a"}}}, profile)
	if err != nil || strings.Join(policy.ProxySites, " ") != "a.example.com 203.0.113.1/32 2001:db8::/32" {
		t.Fatal(policy, err)
	}
	for _, p := range []RoutePolicy{
		{Strategy: "fallback"}, {Primary: "invalid"}, {ProxySites: []string{"0.0.0.0/0"}}, {ProxySites: []string{"example.com,DIRECT"}}, {ProxySites: []string{"https://user@a.com"}}, {ProxySites: []string{"example.com"}, DirectSites: []string{"*.EXAMPLE.COM"}}, {Assignments: []SourceRoute{{IP: "100.90.42.1", Mode: "direct"}, {IP: "100.90.42.1", Mode: "global"}}}, {Assignments: []SourceRoute{{IP: "200.1.1.1", Mode: "smart"}}},
	} {
		if _, e := cleanPolicy(&p, profile); e == nil {
			t.Fatal("unexpected policy", p)
		}
	}
	rules := trafficRules(policy, nil, "smart", "default")
	if len(rules) != 18 || !strings.HasSuffix(rules[0], ",DIRECT") || !strings.HasSuffix(rules[2], ",a") || !strings.Contains(rules[6], "gw-cn") || rules[17] != "MATCH,default" {
		t.Fatal(rules)
	}
}
func TestSmartRoutingResolvesSniffedHosts(t *testing.T) {
	p := &RoutePolicy{DirectSites: []string{"direct.example"}, ProxySites: []string{"proxy.example"}}
	got := trafficRules(p, nil, "smart", "node")
	want := "RULE-SET,gw-bypass,DIRECT,no-resolve|AND,((NETWORK,UDP),(DST-PORT,443),(RULE-SET,gw-force)),REJECT|RULE-SET,gw-force,node,no-resolve|RULE-SET,gw-ai-direct,DIRECT|AND,((NETWORK,UDP),(DST-PORT,443),(RULE-SET,gw-ai-proxy)),REJECT|RULE-SET,gw-ai-proxy,node|RULE-SET,gw-cn,DIRECT|AND,((NETWORK,UDP),(DST-PORT,443)),REJECT|MATCH,node"
	if strings.Join(got, "|") != want {
		t.Fatal(got)
	}
}

func TestDeviceRules(t *testing.T) {
	p := &RoutePolicy{ProxySites: []string{"example.net"}, Assignments: []SourceRoute{{IP: "100.90.42.5", Mode: "direct"}, {IP: "192.168.1.25", Mode: "global", Node: "backup"}}}
	r := trafficRules(p, []LinkPeer{{V4: "100.90.42.5", V6: "fd00::1"}}, "smart", "pool")
	if r[0] != "SRC-IP-CIDR,100.90.42.5/32,DIRECT" || r[1] != "SRC-IP-CIDR,fd00::1/128,DIRECT" || r[4] != "AND,((NETWORK,UDP),(DST-PORT,443),(SRC-IP-CIDR,192.168.1.25/32)),REJECT" || r[5] != "SRC-IP-CIDR,192.168.1.25/32,backup" || r[len(r)-1] != "MATCH,pool" {
		t.Fatal(r)
	}
}
