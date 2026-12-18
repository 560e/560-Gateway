package core

import (
	"context"
	"net"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Probe public DNS service names only, never a client query or an internal suffix.
var dnsChecks = []string{"one.one.one.one", "dns.google"}

func matchesSuffix(host string, list ...string) bool {
	for _, d := range list {
		if d != "" && strings.HasSuffix("."+host, "."+strings.ToLower(d)) {
			return true
		}
	}
	return false
}

func checkNames(n, p Settings) []string {
	var names []string
	for _, name := range dnsChecks {
		if matchesSuffix(name, n.Domain, n.TailDomain) || p.Routing != nil && matchesSuffix(name, p.Routing.DirectSites...) {
			continue
		}
		names = append(names, name)
	}
	return names
}

func trustedProbe(port int, names []string, ipv6 bool) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 2200*time.Millisecond)
	defer cancel()
	server := net.JoinHostPort("127.0.0.1", strconv.Itoa(port))
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, server)
	}}
	results := make(chan bool, len(names))
	for _, name := range names {
		go func() {
			family := "ip4"
			if ipv6 {
				family = "ip"
			}
			ips, err := r.LookupNetIP(ctx, family, name+".")
			v4, v6 := false, !ipv6
			for _, ip := range ips {
				if !public(ip) {
					results <- false
					return
				}
				if ip.Unmap().Is4() {
					v4 = true
				} else {
					v6 = true
				}
			}
			results <- err == nil && v4 && v6
		}()
	}
	for range names {
		select {
		case ok := <-results:
			if ok {
				return true
			}
		case <-ctx.Done():
			return false
		}
	}
	return false
}

type DNSHealth struct {
	Checked, LastFlush, Recovered int64
	Failures, Repairs             int
}

func (h *DNSHealth) observe(now int64, probe func() bool, flush func() bool) {
	h.Checked = now
	if probe() {
		if h.Failures > 0 {
			h.Recovered = now
		}
		h.Failures = 0
		return
	}
	h.Failures++
	if h.LastFlush != 0 && now-h.LastFlush < 300 {
		return
	}
	h.LastFlush = now
	if flush() && probe() {
		h.Repairs++
		h.Recovered = now
		h.Failures = 0
	}
}

func (j *Journal) monitorDNS(l *Lease) {
	n := j.Network
	names := checkNames(n, j.Proxy)
	if !n.SmartDNS || !n.Gateway || len(names) == 0 {
		l.Trusted = DNSHealth{}
		return
	}
	l.Trusted.observe(l.LastProbe, func() bool {
		return trustedProbe(j.Proxy.dnsPort(), names, n.IPv6)
	}, func() bool {
		if controller(j.Proxy, j.Secret, "POST", "cache/dns/flush", nil, nil) != nil {
			return false
		}
		_, err := Run(3, "systemctl", "kill", "--kill-who=main", "--signal=HUP", networkService)
		return err == nil
	})
}

// Mihomo takes a positive CIDR list for fallback. Invert our embedded
// domestic routes once, so DNS and traffic classification share one source
// without downloading a GeoIP database at boot.
var foreign4 = sync.OnceValue(func() []string { return complement("0.0.0.0/0", cn4) })
var foreign6 = sync.OnceValue(func() []string { return complement("::/0", cn6) })

func outsideDomestic(ipv6 bool) []string {
	v := foreign4()
	if !ipv6 {
		return v
	}
	return append(v[:len(v):len(v)], foreign6()...)
}

func complement(root, routes string) []string {
	var prefixes []netip.Prefix
	for _, raw := range strings.Fields(routes) {
		prefixes = append(prefixes, netip.MustParsePrefix(raw).Masked())
	}
	sort.Slice(prefixes, func(i, j int) bool { return prefixes[i].Addr().Less(prefixes[j].Addr()) })
	var result []string
	var visit func(netip.Prefix, []netip.Prefix)
	visit = func(p netip.Prefix, inside []netip.Prefix) {
		if len(inside) == 0 {
			result = append(result, p.String())
			return
		}
		for _, sub := range inside {
			if sub == p {
				return
			}
		}
		bit := p.Bits()
		right := p.Addr().AsSlice()
		right[bit/8] |= 128 >> uint(bit%8)
		addr, _ := netip.AddrFromSlice(right)
		mid := sort.Search(len(inside), func(i int) bool { return !inside[i].Addr().Less(addr) })
		visit(netip.PrefixFrom(p.Addr(), bit+1), inside[:mid])
		visit(netip.PrefixFrom(addr, bit+1), inside[mid:])
	}
	visit(netip.MustParsePrefix(root), prefixes)
	return result
}
