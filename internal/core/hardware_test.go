package core

import (
	"os"
	"strings"
	"testing"
)

func TestHardwareProfiles(t *testing.T) {
	d := identify("OneCloud\x00", "thunder,onecloud\x00amlogic,meson8b", "BOARD=onecloud\nVERSION=25.11", "PRETTY_NAME=\"Debian 12\"", "MemTotal: 987654 kB")
	if !d.OneCloud || !d.Armbian || !d.lite("auto") || d.lite("standard") || !strings.Contains(d.System, "Debian 12") {
		t.Fatal(d)
	}
	for _, v := range []struct {
		mem   int
		light bool
	}{{0, false}, {512, true}, {1024, true}, {2048, false}} {
		h := Hardware{MemoryMiB: v.mem}
		if h.lite("") != v.light || !h.lite("light") {
			t.Fatal(h)
		}
	}
	if recommended(true, true, true) != "tproxy" || recommended(false, true, true) != "tun" || recommended(true, true, false) != "explicit" {
		t.Fatal("kernel fallback")
	}
}
func TestOneCloudNetplan(t *testing.T) {
	p := ipProfile{Settings: Settings{Interface: "end0", Mode: netplanMode, LAN: "10.2.3.4", CIDR: "10.2.3.0/24", Router: "10.2.3.1", Resolver: "10.2.3.1 1.1.1.1"}, UUID: "all-eth-interfaces", File: "10-dhcp-all-interfaces.yaml", OriginalText: `
network:
  version: 2
  renderer: networkd
  ethernets:
    all-eth-interfaces:
      match:
        name: "e*"
      dhcp4: yes
      dhcp6: yes
      ipv6-privacy: yes
`}
	if f := os.Getenv("GW_NETPLAN_FIXTURE"); f != "" {
		b, e := os.ReadFile(f)
		if e != nil {
			t.Fatal(e)
		}
		p.OriginalText = string(b)
	}
	next, e := p.editPlan("10.2.3.9")
	if e != nil || p.Edit != "DHCP" || !strings.Contains(next, "10.2.3.9/24") || !strings.Contains(next, "all-eth-interfaces:") || strings.Count(next, "dhcp6: yes") < 2 {
		t.Fatal(next, e)
	}
	if os.Getenv("GW_NETPLAN_FIXTURE") != "" {
		if err := p.validatePlan(next, "10.2.3.9"); err != nil {
			t.Fatal(next, err)
		}
	}
	p.OriginalText = next
	p.UUID = "00-gw560-end0"
	p.LAN = "10.2.3.9"
	next, e = p.editPlan("10.2.3.10")
	if e != nil || strings.Contains(next, "10.2.3.9/24") || !strings.Contains(next, "10.2.3.10/24") {
		t.Fatal(next, e)
	}
	p.Interface = "eth7"
	if _, e = p.editPlan("10.2.3.11"); e == nil {
		t.Fatal("foreign interface")
	}
	p.Mode = "networkd"
	p.OriginalText = "[Match]\nName=eth7\n[Network]\nDHCP=yes\nIPv6AcceptRA=yes\n"
	p.Resolver = "10.2.3.1"
	next, e = p.editNetworkd("10.2.3.8")
	if e != nil || !strings.Contains(next, "DHCP=ipv6\nAddress=10.2.3.8/24") || !strings.Contains(next, "IPv6AcceptRA=yes") {
		t.Fatal(next, e)
	}
}
