package api

import (
	"context"
	"net"
	"net/netip"
	"strings"
	"sync"
	"time"
)

type resolverResult struct {
	Address string
	OK      bool
	Millis  int64
}
type resolverReport struct {
	Source  string
	Checked int64
	Servers []resolverResult
}
type resolverCache struct {
	sync.Mutex
	config string
	report resolverReport
}

func resolverConfig(conf string) resolverReport {
	r := resolverReport{Source: "resolv.conf", Servers: []resolverResult{}}
	seen := map[string]bool{}
	for _, line := range strings.Split(conf, "\n") {
		if strings.HasPrefix(line, "# ") {
			switch {
			case strings.Contains(line, "560-gateway static"):
				r.Source = "固定配置"
			case strings.Contains(line, "dhcpcd"):
				r.Source = "dhcpcd"
			case strings.Contains(line, "systemd-resolved"):
				r.Source = "systemd-resolved"
			case strings.Contains(line, "NetworkManager"):
				r.Source = "NetworkManager"
			}
		}
		f := strings.Fields(line)
		if len(f) < 2 || f[0] != "nameserver" {
			continue
		}
		ip, err := netip.ParseAddr(f[1])
		if err != nil || ip.IsMulticast() || seen[ip.String()] || len(r.Servers) >= 3 {
			continue
		}
		seen[ip.String()] = true
		r.Servers = append(r.Servers, resolverResult{Address: ip.String()})
	}
	return r
}

func probeResolver(ctx context.Context, server string) bool {
	r := net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		var d net.Dialer
		return d.DialContext(ctx, network, server)
	}}
	ips, err := r.LookupIP(ctx, "ip4", "example.com.")
	return err == nil && len(ips) > 0
}

func (c *resolverCache) check(force bool) resolverReport {
	c.Lock()
	defer c.Unlock()
	conf := read("/etc/resolv.conf")
	ttl := int64(55)
	if force {
		ttl = 3
	}
	if conf == c.config && time.Now().Unix()-c.report.Checked < ttl {
		return c.report
	}
	r := resolverConfig(conf)
	ctx, cancel := context.WithTimeout(context.Background(), 2500*time.Millisecond)
	defer cancel()
	var wg sync.WaitGroup
	for i := range r.Servers {
		wg.Go(func() {
			row := &r.Servers[i]
			start := time.Now()
			row.OK = probeResolver(ctx, net.JoinHostPort(row.Address, "53"))
			row.Millis = time.Since(start).Milliseconds()
		})
	}
	wg.Wait()
	r.Checked = time.Now().Unix()
	c.config, c.report = conf, r
	return r
}
