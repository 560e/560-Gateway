package core

import (
	"strings"
	"testing"
)

func TestAICatalog(t *testing.T) {
	companies := map[string]bool{}
	direct := 0
	for _, c := range aiCompanies {
		if companies[c.Company] || c.Company == "" || c.Platform == "" || len(c.Domains) == 0 {
			t.Fatal(c.Company)
		}
		companies[c.Company] = true
		if c.Direct {
			direct++
		}
		opposite := aiDomains(!c.Direct)
		for _, h := range c.Domains {
			if v, e := siteName(h); e != nil || h != v || matchesSuffix(h, opposite...) {
				t.Fatal(h, e)
			}
		}
	}
	if len(companies) != 15 || direct != 7 {
		t.Fatal(companies)
	}
}
func TestAIDefaults(t *testing.T) {
	p := Profile{Proxies: []Node{{Name: "node", Type: "vless", UDP: true}}, Rules: []string{"MATCH,node"}}
	s := Settings{Mode: "rule"}
	m := map[string]any{}
	if err := addRouting(m, p, s, nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(m["rules"].([]string), "|"); got != "RULE-SET,gw-ai-direct,DIRECT,no-resolve|RULE-SET,gw-ai-proxy,node,no-resolve|MATCH,node" {
		t.Fatal(got)
	}
	s.Routing = &RoutePolicy{DirectSites: []string{"chatgpt.com", "google.com", "api.anthropic.com"}, ProxySites: []string{"deepseek.com", "baidu.com"}}
	if err := smartResolver(m, p, s); err != nil {
		t.Fatal(err)
	}
	d := m["dns"].(Map)["nameserver-policy"].(Map)
	for h, local := range map[string]bool{"chatgpt.com": true, "google.com": true, "api.anthropic.com": true, "anthropic.com": false, "deepseek.com": false, "baidu.com": false, "grok.com": false, "doubao.com": true} {
		if v, ok := d["+."+h].([]string); !ok || len(v) == 0 || (v[0] == "223.5.5.5") != local {
			t.Fatal(h, v)
		}
	}
	if d["+.gemini.google.com"] != nil || d["+.yiyan.baidu.com"] != nil || len(s.Routing.ProxySites) != 2 {
		t.Fatal("overrode parent or modified saved sites")
	}
}
