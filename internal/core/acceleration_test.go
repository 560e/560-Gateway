package core

import (
	"strings"
	"testing"
)

func TestAccelerationProfile(t *testing.T) {
	tcp := map[string]any{"type": "vless", "network": "tcp"}
	ws := map[string]any{"type": "vless", "network": "ws"}
	dns := Map{"nameserver": []string{"223.5.5.5"}}
	m := map[string]any{"proxies": []any{tcp, ws}, "dns": dns}
	a := &Acceleration{Concurrent: true, CacheDNS: true, FastOpen: true, KeepAlive: true, Multiplex: "h2mux"}
	if accelerate(m, a) != nil || len(m) != 2 || len(tcp) != 2 {
		t.Fatal(m)
	}
	a.Enabled = true
	if accelerate(m, a) != nil || tcp["tfo"] != true || tcp["smux"] == nil || len(ws) != 2 || dns["cache-algorithm"] != "arc" || dns["nameserver"].([]string)[0] != "223.5.5.5" || m["tcp-concurrent"] != true || m["keep-alive-idle"] != 30 {
		t.Fatal(m)
	}
	a.Multiplex = "unknown"
	if accelerate(m, a) != Invalid {
		t.Fatal("invalid multiplex accepted")
	}
}
func TestAccelerationSelection(t *testing.T) {
	p := Profile{Proxies: []Node{{Name: "a", Type: "vless", UDP: true}, {Name: "b", Type: "vless", UDP: true}}}
	for _, mode := range []string{"fallback", "url-test"} {
		r, e := cleanPolicy(&RoutePolicy{Strategy: mode}, p)
		if e != nil || r.Strategy != mode {
			t.Fatal(mode, e)
		}
	}
}

func TestAccelerationDefaultsAndOptOut(t *testing.T) {
	s := Settings{Kind: "proxy", YAML: testLinks, Port: 7890, Mode: "rule"}
	for _, enabled := range []bool{true, false} {
		if !enabled {
			s.Acceleration = &Acceleration{}
		}
		cfg, err := Generate(s, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		for _, flag := range []string{"tcp-concurrent: true", "cache-algorithm: arc", "keep-alive-idle: 30"} {
			if strings.Contains(string(cfg), flag) != enabled {
				t.Fatalf("enabled=%v flag=%s", enabled, flag)
			}
		}
		if strings.Contains(string(cfg), "tfo: true") || strings.Contains(string(cfg), "smux:") {
			t.Fatal("unexpected optional transport")
		}
		if publicSettings(s)["settings"].(Settings).Acceleration.Enabled != enabled {
			t.Fatal("status mismatch")
		}
	}
}
