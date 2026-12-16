package core

import (
	"net/netip"
	"os"
	"strings"
	"testing"
)

func TestAddressProfiles(t *testing.T) {
	base := ipProfile{Settings: Settings{Interface: "eno9", CIDR: "172.20.4.0/23", LAN: "172.20.4.9", Router: "172.20.5.254", Resolver: "9.9.9.9"}}
	for _, v := range []string{"172.20.4.0", "172.20.5.255", "172.20.5.254", "172.20.6.9", "::1"} {
		if hostAllowed(netip.MustParsePrefix(base.CIDR), netip.MustParseAddr(v), base.Router) {
			t.Fatal(v)
		}
	}
	for _, method := range []string{"static", "dhcp"} {
		p := base
		p.Method = method
		p.OriginalText = "auto eno9\niface eno9 inet " + method + "\n"
		if method == "static" {
			p.OriginalText += " address 172.20.4.9/23\n gateway 172.20.5.254\n post-up /usr/bin/true\n"
		}
		p.OriginalText += "iface eno9 inet6 auto\niface eth1 inet dhcp\n"
		s, e := p.render("172.20.5.2")
		if e != nil || !strings.Contains(s, "address 172.20.5.2/23") || !strings.Contains(s, "gateway 172.20.5.254") || !strings.HasSuffix(s, "iface eno9 inet6 auto\niface eth1 inet dhcp\n") || method == "dhcp" && !strings.Contains(s, "dns-nameservers 9.9.9.9") {
			t.Fatal(s, e)
		}
	}
}

// Run only inside a private mount and network namespace with temporary /etc/network and State.
func TestAddressNamespace(t *testing.T) {
	if os.Getenv("GW_IP_FIXTURE") != "private" || readTrim(State+"/fixture") != "private" {
		t.Skip()
	}
	j := Journal{}
	b, a, e := j.addressPlan(Settings{Original: "10.24.16.20", Interface: "test0", LAN: "10.24.16.39"})
	if e != nil {
		t.Fatal(j.ipInfo(), e)
	}
	j.Change = Change{ID: "test", Before: b, After: a}
	if e = j.stageIP(); e != nil {
		t.Fatal("stage", e)
	}
	j.Change.IPAdded = true
	if e = j.commitIP(); e != nil {
		t.Fatal("commit", e)
	}
	if !strings.Contains(readTrim("/etc/network/interfaces"), "address 10.24.16.39") {
		t.Fatal("not saved")
	}
	if e = j.undoIP(); e != nil || localIP(netip.MustParseAddr(a.LAN)) || !localIP(netip.MustParseAddr(b.LAN)) {
		t.Fatal("rollback", e)
	}
	if _, e = detectProfile(""); e != nil {
		t.Fatal("restore", e)
	}
	j.Change.ID = "second"
	if e = j.stageIP(); e != nil {
		t.Fatal(e)
	}
	if e = j.commitIP(); e != nil {
		t.Fatal(e)
	}
}
