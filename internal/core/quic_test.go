package core

import (
	"strings"
	"testing"
)

func TestQUICCompatibility(t *testing.T) {
	p := Profile{Proxies: []Node{{Type: "vless", UDP: true, Name: "node"}}}
	for _, allow := range []bool{false, true} {
		s := Settings{Mode: "rule", Gateway: true, Transparent: true, IPv6: true, Routing: &RoutePolicy{AllowProxyQUIC: allow}}
		listeners := []Map{{"name": "gateway-transparent"}, {"name": "gateway-v6"}}
		m := map[string]any{}
		if err := addRouting(m, p, s, listeners); err != nil {
			t.Fatal(err)
		}
		for _, l := range listeners {
			rules := m["sub-rules"].(Map)[l["rule"].(string)].([]string)
			if strings.Contains(strings.Join(rules, "|"), "REJECT") == allow {
				t.Fatal(rules)
			}
		}
	}
	ls := delayListeners(nil, Settings{}, p, "test")
	if len(ls) != 2 || ls[0]["listen"] != "127.56.0.1" || ls[0]["target"] != "www.gstatic.com:443" || ls[0]["proxy"] != "node" || ls[0]["network"].([]string)[0] != "udp" {
		t.Fatal("unexpected QUIC probe entry")
	}
}
