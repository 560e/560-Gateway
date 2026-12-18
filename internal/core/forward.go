package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"regexp"
	"slices"
	"sort"
	"strings"
)

// Only take ownership of interfaces that had IPv4 forwarding disabled.
// The mesh guard and LAN policy must both admit new LAN-to-mesh flows.
type meshLease struct {
	Boot, Owner, Sum   string
	Interfaces         []string
	Shared, SharedCIDR string
	Targets            string
	Tun                bool
	IPv6               *meshIPv6
}

const meshFile = State + "/mesh-forward.json"

func (m meshLease) save() error { return Atomic(meshFile, JSON(m)) }
func meshLoad() (meshLease, error) {
	var m meshLease
	b, e := os.ReadFile(meshFile)
	if os.IsNotExist(e) {
		return m, nil
	}
	if e != nil || json.Unmarshal(b, &m) != nil || boot() == "" {
		return m, Conflict
	}
	if m.Boot != boot() {
		return meshLease{}, nil
	}
	return m, nil
}
func needsMesh(s Settings) bool { return s.Exit || len(s.Routes) > 0 }
func meshInterfaces(s Settings) ([]string, error) {
	if !needsMesh(s) {
		return nil, nil
	}
	if _, e := net.InterfaceByName("tailscale0"); e != nil {
		return nil, Offline
	}
	set := map[string]bool{"tailscale0": true}
	routes, e := ipJSON("route", "show", "table", "main")
	if e != nil {
		return nil, e
	}
	for _, dst := range append([]string{"default"}, s.Routes...) {
		if dst == "default" && !s.Exit {
			continue
		}
		found := false
		for _, r := range routes {
			if r.Dst == dst && r.Dev != "tailscale0" && r.Dev != "lo" && regexp.MustCompile("^[a-zA-Z0-9_-][a-zA-Z0-9_.-]{0,14}$").MatchString(r.Dev) {
				set[r.Dev] = true
				found = true
			}
		}
		if !found {
			return nil, Conflict
		}
	}
	var names []string
	for k := range set {
		names = append(names, k)
	}
	sort.Strings(names)
	return names, nil
}
func (m meshLease) table() (string, error) {
	b, e := Run(3, "nft", "list", "tables")
	if e != nil {
		return "", e
	}
	if !strings.Contains("\n"+string(b), "\ntable inet gw560_mesh\n") {
		if m.Sum != "" {
			return "", Conflict
		}
		return "", nil
	}
	b, e = Run(3, "nft", "-s", "list", "table", "inet", "gw560_mesh")
	if e != nil || m.Owner == "" || !strings.Contains(string(b), "gw560-"+m.Owner) || m.Sum != "" && Hash(b) != m.Sum {
		return "", Conflict
	}
	return Hash(b), nil
}
func meshPath(name string) string { return (Lease{Interface: name}).forwardPath() }
func meshForward(s Settings, check bool, network ...Settings) error {
	m, e := meshLoad()
	if e != nil {
		return e
	}
	if m.Owner == "" && !needsMesh(s) {
		return nil
	}
	names, e := meshInterfaces(s)
	if e != nil {
		return e
	}
	next := meshLease{Boot: boot(), Owner: m.Owner}
	if next.Boot == "" {
		return Offline
	}
	if next.Owner == "" {
		next.Owner = Token()[:16]
	}
	// When Mesh owns IPv4 forwarding, grant only the managed same-port
	// return path. The independent LAN table still enforces per-device rules.
	if len(network) > 0 && network[0].Gateway && network[0].Enabled {
		n := network[0]
		if e = checkGateway(n); e != nil {
			return e
		}
		next.Tun = n.WorkMode == "tun"
		next.Shared = n.Interface
		next.SharedCIDR = n.CIDR
		next.Targets = meshForwardSet(n.CIDR)
		if slices.Contains(m.Interfaces, n.Interface) && !slices.Contains(names, n.Interface) {
			names = append(names, n.Interface)
			sort.Strings(names)
		}
	}
	old := map[string]bool{}
	for _, name := range m.Interfaces {
		old[name] = true
	}
	for _, name := range names {
		v := readTrim(meshPath(name))
		if v != "1" && v != "0" {
			return Offline
		}
		if old[name] || v == "0" {
			next.Interfaces = append(next.Interfaces, name)
		}
		delete(old, name)
	}
	if s.Exit {
		next.IPv6 = m.IPv6
		if m.IPv6 == nil {
			next.IPv6, e = ipv6Plan()
			if e != nil {
				return e
			}
		} else if readTrim(v6Forward) != "1" && m.Sum != "" {
			return errors.New("IPv6 转发已被其他服务关闭")
		}
	}
	if next.IPv6 == nil && len(next.Interfaces) == 0 && len(m.Interfaces) == 0 && m.Owner == "" {
		return nil
	}
	current, e := m.table()
	if e != nil {
		return e
	}
	if current != "" && m.Sum != "" && next.Targets == m.Targets && next.IPv6 == m.IPv6 && next.Tun == m.Tun && next.Shared == m.Shared && next.SharedCIDR == m.SharedCIDR && strings.Join(next.Interfaces, ",") == strings.Join(m.Interfaces, ",") {
		for _, name := range next.Interfaces {
			if readTrim(meshPath(name)) != "1" {
				// The lease and filter hash were verified above. A recreated
				// tailscale0 can lose its per-interface forwarding flag.
				if check || readTrim(meshPath(name)) != "0" {
					return Conflict
				}
				if err := os.WriteFile(meshPath(name), []byte("1"), 0600); err != nil {
					return err
				}
			}
		}
		return nil
	}
	var b strings.Builder
	if current != "" {
		b.WriteString("delete table inet gw560_mesh\n")
	}
	if len(next.Interfaces) > 0 || next.IPv6 != nil {
		fmt.Fprintf(&b, "create table inet gw560_mesh { comment \"gw560-%s\"; }\ntable inet gw560_mesh {\n chain guard { type filter hook forward priority -6; policy accept;\n", next.Owner)
		if next.IPv6 != nil {
			// Linux enables IPv6 forwarding globally. Only allow Mesh-originated flows and replies.
			b.WriteString("meta nfproto ipv6 iifname \"tailscale0\" return\nmeta nfproto ipv6 oifname \"tailscale0\" ct state established,related return\nmeta nfproto ipv6 drop\n")
		}
		for _, name := range next.Interfaces {
			if name != "tailscale0" {
				if name == next.Shared {
					if next.Targets != "" {
						fmt.Fprintf(&b, "iifname %q oifname \"tailscale0\" ip saddr %s ip daddr { %s } return\n", name, next.SharedCIDR, next.Targets)
					}
					if next.Tun {
						fmt.Fprintf(&b, "meta nfproto ipv4 iifname %q oifname %q ip saddr %s return\n", name, tunName, next.SharedCIDR)
					}
					fmt.Fprintf(&b, "meta nfproto ipv4 iifname %q oifname %q ct direction reply ct state established,related return\nmeta nfproto ipv4 iifname %q oifname %q ip saddr %s return\n", name, name, name, name, next.SharedCIDR)
				}
				fmt.Fprintf(&b, "meta nfproto ipv4 iifname %q oifname \"tailscale0\" ct state established,related return\nmeta nfproto ipv4 iifname %q drop\n", name, name)
			}
		}
		b.WriteString("}\n}\n")
	} else {
		next.Owner = ""
	}
	if b.Len() > 0 {
		if e = pipeline("nft", b.String(), "-c", "-f", "-"); e != nil {
			return e
		}
	}
	if check {
		return nil
	}
	// Stop forwarding before withdrawing the filter. Activating uses the reverse order.
	if m.IPv6 != nil && next.IPv6 == nil {
		// A crash during withdrawal must allow recovery to reinstall the previous policy.
		withdrawing := m
		withdrawing.Sum = ""
		if e = withdrawing.save(); e != nil {
			return e
		}
		if e = m.IPv6.switchForwarding(false); e != nil {
			return e
		}
	}
	for name := range old {
		if readTrim(meshPath(name)) == "1" && os.WriteFile(meshPath(name), []byte("0"), 0600) != nil {
			return Offline
		}
	}
	// Keep the token across either side of an interrupted nft transaction.
	pending := next
	if pending.Owner == "" {
		pending.Owner = m.Owner
	}
	if pending.save() != nil {
		return Offline
	}
	if b.Len() > 0 {
		if e = pipeline("nft", b.String(), "-f", "-"); e != nil {
			return e
		}
	}
	next.Sum, e = next.table()
	if e != nil {
		return e
	}
	for _, name := range next.Interfaces {
		if os.WriteFile(meshPath(name), []byte("1"), 0600) != nil {
			return Offline
		}
	}
	if next.IPv6 != nil {
		if e = next.IPv6.switchForwarding(true); e != nil {
			return e
		}
	}
	return next.save()
}
