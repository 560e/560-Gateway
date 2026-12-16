package core

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strings"
)

func validDevices(s Settings) bool {
	i, e := net.InterfaceByName(s.Interface)
	if e != nil || i.Flags&net.FlagUp == 0 || i.Name == "tailscale0" || !regexp.MustCompile("^[a-zA-Z0-9_.-]{1,15}$").MatchString(s.Interface) {
		return false
	}
	p, e := netip.ParsePrefix(s.CIDR)
	if e != nil || !p.Addr().Is4() || p.Bits() < 8 || p.Bits() > 30 || p != p.Masked() || !p.Addr().IsPrivate() {
		return false
	}
	found := false
	as, _ := i.Addrs()
	for _, a := range as {
		v, e := netip.ParsePrefix(a.String())
		if e == nil && v.Masked() == p && v.Addr().String() == s.LAN {
			found = true
		}
	}
	seen := map[string]bool{s.LAN: true}
	for _, ip := range s.Devices {
		v, e := netip.ParseAddr(ip)
		if e != nil || !p.Contains(v) || seen[ip] || v == p.Addr() || !p.Contains(v.Next()) {
			return false
		}
		seen[ip] = true
	}
	return found && (len(s.Devices) > 0 || s.Gateway && s.Kind == "network") && len(s.Devices) <= 128
}

type Resources struct{ Mark, Table, Priority int }

func allocate(used uint32, tables, priorities map[int]bool) (Resources, error) {
	var r Resources
	for bit := 1; bit < 1<<16; bit <<= 1 {
		if used&uint32(bit) == 0 {
			r.Mark = bit
			break
		}
	}
	for n := 10560; n < 10660; n++ {
		if !tables[n] {
			r.Table = n
			break
		}
	}
	for n := 1560; n < 1660; n++ {
		if !priorities[n] {
			r.Priority = n
			break
		}
	}
	if r.Mark == 0 || r.Table == 0 || r.Priority == 0 {
		return r, Conflict
	}
	return r, nil
}

// Render is also exercised inside an isolated namespace. Only the agent can install the reviewed batch.
func Render(s Settings, r Resources, protected []netip.Prefix, healthy bool) (string, error) {
	if !s.IPv4 || !validDevices(s) || s.Failure != "block" && s.Failure != "direct" {
		return "", Invalid
	}
	exclude := []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/3"}
	for _, p := range protected {
		if p.Addr().Is4() && p.Bits() != 0 {
			exclude = append(exclude, p.String())
		}
	}
	clients := strings.Join(s.Devices, ", ")
	listener := "127.0.0.1"
	if s.Listener != "" {
		addr, err := netip.ParseAddr(s.Listener)
		if err != nil || !addr.Is4() {
			return "", Invalid
		}
		listener = addr.String()
	}
	action := fmt.Sprintf("meta mark set meta mark | %#x tproxy ip to %s:%d accept", r.Mark, listener, s.transparentPort())
	if !healthy {
		action = "drop"
		if s.Failure == "direct" {
			action = "return"
		}
	}
	nat := ""
	if s.NAT {
		nat = fmt.Sprintf(`chain post { type nat hook postrouting priority srcnat; policy accept;
 iifname "%s" oifname "%s" ip saddr @clients ip daddr != @protected masquerade
 }`, s.Interface, s.Interface)
	}
	return fmt.Sprintf(`table inet gateway560 {
 set clients { type ipv4_addr; elements = { %s } }
 set protected { type ipv4_addr; flags interval; auto-merge; elements = { %s } }
 chain pre { type filter hook prerouting priority mangle; policy accept;
 iifname != "%s" return
 ip saddr != @clients return
 fib daddr type local return
 ip daddr @protected return
 meta l4proto { tcp, udp } th dport 53 return
 meta mark 0 meta l4proto { tcp, udp } %s
 }
 chain guard { type filter hook input priority filter; policy accept;
 iifname != "lo" meta l4proto { tcp, udp } th dport %d drop
 }
 %s
}
`, clients, strings.Join(exclude, ", "), s.Interface, action, s.transparentPort(), nat), nil
}
