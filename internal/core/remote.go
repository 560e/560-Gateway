package core

import (
	"net/netip"
	"slices"
	"strings"
)

type RemoteSubnet struct {
	CIDR, Node, Peer, State string
	Online                  bool
}

func routePrefix(dst string) netip.Prefix {
	if a, err := netip.ParseAddr(dst); err == nil {
		return netip.PrefixFrom(a, a.BitLen())
	}
	p, _ := netip.ParsePrefix(dst)
	return p
}

func privateRoute(p netip.Prefix) bool {
	if !p.IsValid() || !p.Addr().Is4() || p != p.Masked() {
		return false
	}
	for _, s := range []string{"10.0.0.0/8", "172.16.0.0/12", "192.168.0.0/16"} {
		n := netip.MustParsePrefix(s)
		if n.Contains(p.Addr()) && p.Bits() >= n.Bits() {
			return true
		}
	}
	return false
}

// Only use concrete Tailscale routes. An exit node's default route never
// grants the LAN access to arbitrary destinations.
func meshPaths(routes []route, lan string) (map[string]string, []string) {
	local := []netip.Prefix{routePrefix(lan)}
	for _, r := range routes {
		if r.Dev != "tailscale0" && r.Dev != tunName && r.Gateway == "" && r.Type != "broadcast" {
			if p := routePrefix(r.Dst); p.IsValid() && p.Bits() > 0 {
				local = append(local, p)
			}
		}
	}
	states := map[string]string{}
	var allowed []string
	for _, r := range routes {
		if r.Dev != "tailscale0" || number(r.Table) != 52 || (r.Type != "" && r.Type != "unicast") {
			continue
		}
		p := routePrefix(r.Dst)
		peer := p.IsSingleIP() && netip.MustParsePrefix("100.64.0.0/10").Contains(p.Addr()) && r.Dst != "100.100.100.100"
		if !peer && !privateRoute(p) {
			continue
		}
		if slices.ContainsFunc(local, func(n netip.Prefix) bool { return n.Overlaps(p) }) {
			states[p.String()] = "与本地网段冲突"
			continue
		}
		states[p.String()] = "路由已安装"
		allowed = append(allowed, p.String())
	}
	slices.Sort(allowed)
	return states, slices.Compact(allowed)
}

func meshForwardSet(lan string) string {
	rows, err := ipJSON("route", "show", "table", "all")
	if err != nil {
		return ""
	}
	_, dst := meshPaths(rows, lan)
	return strings.Join(dst, ", ")
}

func (st *MeshStatus) remoteSubnets(lan string) {
	rows, err := ipJSON("route", "show", "table", "all")
	states, _ := meshPaths(rows, lan)
	for _, peer := range st.Peers {
		ip := ""
		for _, v := range peer.TailscaleIPs {
			if a, e := netip.ParseAddr(v); e == nil && a.Is4() {
				ip = v
				break
			}
		}
		for _, dst := range peer.AllowedIPs {
			p := routePrefix(dst)
			if !privateRoute(p) {
				continue
			}
			state := states[p.String()]
			switch {
			case !peer.Online || peer.Expired:
				state = "节点离线或已过期"
			case err != nil:
				state = "无法读取路由表"
			case state == "与本地网段冲突":
			case st.Settings != nil && !st.Settings.AcceptRoutes:
				state = "未接收远程路由"
			case state == "":
				state = "未安装，请核对审批与访问权限"
			}
			st.RemoteSubnets = append(st.RemoteSubnets, RemoteSubnet{p.String(), peer.HostName, ip, state, peer.Online && !peer.Expired})
		}
	}
}
