package core

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestDeviceDeny(t *testing.T) {
	if os.Getenv("GW_DEVICE_LAB") != "yes" {
		t.Skip("requires isolated lanlab interface")
	}
	for _, gateway := range []bool{false, true} {
		s, err := networkSettings(Settings{Kind: "network", Gateway: gateway, Enabled: true, IPv4: true, NAT: true, Interface: "lanlab", LAN: "192.168.38.2", CIDR: "192.168.38.0/24", Router: "192.168.38.1", Failure: "block", Clients: []Device{{IP: "192.168.38.10", Policy: "deny", DNS: true}, {IP: "192.168.38.11", Policy: "direct"}}})
		if err != nil {
			t.Fatal(err)
		}
		if s.Clients[0].DNS {
			t.Fatal("denied device retained DNS")
		}
		for _, healthy := range []bool{true, false} {
			rules, err := (Lease{Owner: "lab", R: Resources{Mark: 1, Table: 10560, Priority: 1560}}).render(s, nil, healthy)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(rules, "ip saddr { 192.168.38.10 } drop") && !strings.Contains(rules, "ip saddr { 192.168.38.10 } counter name denied drop") {
				t.Fatal(rules)
			}
			cmd := exec.Command("nft", "-c", "-f", "-")
			cmd.Stdin = strings.NewReader(rules)
			if out, e := cmd.CombinedOutput(); e != nil {
				t.Fatalf("%s: %v", out, e)
			}
		}
	}
}
