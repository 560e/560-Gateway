package core

import (
	"gopkg.in/yaml.v3"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestDNSFallbackRanges(t *testing.T) {
	for _, v6 := range []bool{false, true} {
		ranges := outsideDomestic(v6)
		t.Log("fallback prefixes", len(ranges))
		for raw, want := range map[string]bool{"223.5.5.5": false, "1.1.1.1": true, "0.0.0.0": true, "255.255.255.255": true, "2400:3200::1": false, "2606:4700:4700::1111": v6, "::": v6} {
			a := netip.MustParseAddr(raw)
			got := false
			for _, s := range ranges {
				if netip.MustParsePrefix(s).Contains(a) {
					got = true
					break
				}
			}
			if got != want {
				t.Errorf("%s fallback=%v", raw, got)
			}
		}
	}
}

func TestSmartDNSProfile(t *testing.T) {
	s := Settings{YAML: testLinks, Mode: "rule", Port: 7890, Transparent: true, Gateway: true, SmartDNS: true, IPv6: true, Routing: &RoutePolicy{ProxySites: []string{"example.com"}, DirectSites: []string{"local.example.com"}}}
	b, e := Generate(s, "fixture")
	if e != nil {
		t.Fatal(e)
	}
	var m map[string]any
	if e = yaml.Unmarshal(b, &m); e != nil {
		t.Fatal(e)
	}
	dns := m["dns"].(map[string]any)
	sniff := m["sniffer"].(map[string]any)
	if dns["fallback-lazy-query"] != true || dns["ipv6"] != true || sniff["force-dns-mapping"] != true || sniff["sniff"].(map[string]any)["QUIC"] == nil {
		t.Fatal("missing dual stack DNS/sniffer")
	}
	if bin := os.Getenv("GW_TEST_MIHOMO"); bin != "" {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, "config.yaml"), b, 0600); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(bin, "-t", "-d", dir).CombinedOutput(); err != nil {
			t.Fatal(err, string(out))
		}
	}
}

func TestDNSHealthRetry(t *testing.T) {
	var h DNSHealth
	flushes := 0
	flush := func() bool { flushes++; return true }
	fail := func() bool { return false }
	h.observe(100, fail, flush)
	if h.Failures != 1 || flushes != 1 || h.Repairs != 0 {
		t.Fatal(h)
	}
	h.observe(160, fail, flush)
	if h.Failures != 2 || flushes != 1 {
		t.Fatal(h)
	}
	h.observe(220, func() bool { return true }, flush)
	if h.Failures != 0 || h.Recovered != 220 || h.Repairs != 0 {
		t.Fatal(h)
	}
	h.observe(401, func() bool { return flushes == 2 }, flush)
	if h.Failures != 0 || h.Repairs != 1 || h.Recovered != 401 {
		t.Fatal(h)
	}
}

func TestDNSCheckExclusions(t *testing.T) {
	p := Settings{Gateway: true, Routing: &RoutePolicy{DirectSites: []string{"dns.google"}}}
	if len(checkNames(Settings{TailDomain: "ONE.ONE"}, p)) != 0 {
		t.Fatal("internal or direct suffix probed")
	}
	m := map[string]any{}
	if err := smartResolver(m, Profile{Proxies: []Node{{Name: "node", UDP: true, Type: "vless"}}}, p); err != nil {
		t.Fatal(err)
	}
	dns := m["dns"].(Map)
	policy := dns["nameserver-policy"].(Map)
	if policy["dns.google"] != nil || policy["+.dns.google"].([]string)[0] != "223.5.5.5" || len(policy["one.one.one.one"].([]string)) != 2 {
		t.Fatal(policy)
	}
}
